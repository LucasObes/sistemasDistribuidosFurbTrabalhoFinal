package main

// Este arquivo é o coração do sistema: a máquina de estados da saga do vídeo.
//
//   upload ──► PENDING_QUOTA ──QuotaReserved──► SCANNING ──CLEAN──► IN_REVIEW ──aprovado──► PUBLISHED
//                   │                              │                     │
//             QuotaRejected              INFECTED/ERROR/timeout      reprovado
//                   ▼                              ▼                     ▼
//             REJECTED_QUOTA                    REJECTED              REJECTED
//
// Toda transição usa "UPDATE ... WHERE status = <estado esperado>". Essa
// guarda de estado é o que torna a saga segura contra mensagens duplicadas,
// fora de ordem ou atrasadas (F3, F7): se o vídeo não está mais no estado
// esperado, a mensagem é simplesmente descartada.
//
// Compensação (F1): ao rejeitar, o arquivo é apagado da quarentena e o evento
// VideoRejected é publicado. Ele é consumido pelo quota-service (libera a cota)
// e pelo notification-service (avisa o dono).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
	"streamhub/libs/postgres"
	"streamhub/libs/storage"
)

const (
	StatusPendingQuota  = "PENDING_QUOTA"
	StatusScanning      = "SCANNING"
	StatusInReview      = "IN_REVIEW"
	StatusPublished     = "PUBLISHED"
	StatusRejected      = "REJECTED"
	StatusRejectedQuota = "REJECTED_QUOTA"
)

var ErrWrongState = errors.New("video is not in the expected state")

type Video struct {
	ID           string     `json:"id"`
	OwnerID      int64      `json:"ownerId"`
	OwnerName    string     `json:"ownerName"`
	Title        string     `json:"title"`
	FileName     string     `json:"fileName"`
	ContentType  string     `json:"contentType"`
	SizeBytes    int64      `json:"sizeBytes"`
	StorageKey   string     `json:"-"`
	Status       string     `json:"status"`
	Reason       *string    `json:"reason"`
	Detail       *string    `json:"detail"`
	ReviewedBy   *string    `json:"reviewedBy"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	ScanDeadline *time.Time `json:"scanDeadline"`
	// IdempotencyKey vem do header Idempotency-Key do upload (ex.: id da importação).
	IdempotencyKey string `json:"-"`
}

const videoColumns = `id, owner_id, owner_name, title, file_name, content_type, size_bytes, storage_key,
                      status, reason, detail, reviewed_by, created_at, updated_at, scan_deadline`

func scanVideo(row pgx.Row) (Video, error) {
	var v Video
	err := row.Scan(&v.ID, &v.OwnerID, &v.OwnerName, &v.Title, &v.FileName, &v.ContentType, &v.SizeBytes,
		&v.StorageKey, &v.Status, &v.Reason, &v.Detail, &v.ReviewedBy, &v.CreatedAt, &v.UpdatedAt, &v.ScanDeadline)
	return v, err
}

type Saga struct {
	log           *slog.Logger
	db            postgres.Database
	store         storage.Storage
	stagingBucket string
	publicBucket  string
	scanTimeout   time.Duration
}

// HandleMessage é chamado pelo consumidor da fila video.events.
func (s *Saga) HandleMessage(ctx context.Context, env messaging.Envelope) error {
	return postgres.InTx(ctx, s.db, func(tx pgx.Tx) error {
		first, err := postgres.MarkProcessed(ctx, tx, env.MessageID)

		if err != nil {
			return err
		}

		if !first {
			s.log.Info("duplicate message ignored", "type", env.Type, "messageId", env.MessageID)
			return nil
		}

		switch env.Type {
		case contracts.TypeQuotaReserved:
			var p contracts.QuotaReserved

			if err := env.Decode(&p); err != nil {
				return err
			}

			return s.onQuotaReserved(ctx, tx, p)
		case contracts.TypeQuotaRejected:
			var p contracts.QuotaRejected

			if err := env.Decode(&p); err != nil {
				return err
			}

			return s.onQuotaRejected(ctx, tx, p)
		case contracts.TypeVideoScanned:
			var p contracts.VideoScanned

			if err := env.Decode(&p); err != nil {
				return err
			}

			return s.onVideoScanned(ctx, tx, p)
		default:
			s.log.Warn("unknown message type ignored", "type", env.Type)
			return nil
		}
	})
}

// Passo 1 (chamado pela API): o arquivo já está na quarentena; registra o
// vídeo e pede a reserva de cota.
func (s *Saga) Start(ctx context.Context, v Video) error {
	return postgres.InTx(ctx, s.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO videos(id, owner_id, owner_name, title, file_name, content_type, size_bytes, storage_key, status, idempotency_key)
		                        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10, ''))`,
			v.ID, v.OwnerID, v.OwnerName, v.Title, v.FileName, v.ContentType, v.SizeBytes, v.StorageKey, StatusPendingQuota, v.IdempotencyKey)

		if err != nil {
			return err
		}

		if err := addHistory(ctx, tx, v.ID, StatusPendingQuota, "upload recebido, aguardando cota"); err != nil {
			return err
		}

		return postgres.Enqueue(ctx, tx, contracts.TypeQuotaRequested, v.ID, contracts.QuotaRequested{VideoID: v.ID, UserID: v.OwnerID})
	})
}

// Passo 2: cota reservada → pede o scan de vírus e arma o timeout.
func (s *Saga) onQuotaReserved(ctx context.Context, tx pgx.Tx, p contracts.QuotaReserved) error {
	v, err := s.lockVideo(ctx, tx, p.VideoID, StatusPendingQuota)

	if err != nil {
		return ignoreWrongState(s.log, err, "QuotaReserved", p.VideoID)
	}

	deadline := time.Now().Add(s.scanTimeout)

	if _, err := tx.Exec(ctx, `UPDATE videos SET status=$2, scan_deadline=$3, updated_at=now() WHERE id=$1`,
		v.ID, StatusScanning, deadline); err != nil {
		return err
	}

	if err := addHistory(ctx, tx, v.ID, StatusScanning, "cota reservada, enviado para análise de vírus"); err != nil {
		return err
	}

	s.log.Info("quota reserved, requesting scan", "videoId", v.ID, "deadline", deadline.Format(time.RFC3339))
	return postgres.Enqueue(ctx, tx, contracts.TypeScanRequested, v.ID,
		contracts.ScanRequested{VideoID: v.ID, Bucket: s.stagingBucket, Key: v.StorageKey})
}

// Passo 2 (falha): sem cota → compensa (apaga o arquivo) e termina.
func (s *Saga) onQuotaRejected(ctx context.Context, tx pgx.Tx, p contracts.QuotaRejected) error {
	v, err := s.lockVideo(ctx, tx, p.VideoID, StatusPendingQuota)

	if err != nil {
		return ignoreWrongState(s.log, err, "QuotaRejected", p.VideoID)
	}

	return s.reject(ctx, tx, v, StatusRejectedQuota, contracts.ReasonQuotaExceeded, "cota de uploads esgotada")
}

// Passo 3: resultado do scan. Se chegar depois do timeout, o vídeo já não está
// mais em SCANNING e o resultado atrasado é descartado (F7).
func (s *Saga) onVideoScanned(ctx context.Context, tx pgx.Tx, p contracts.VideoScanned) error {
	v, err := s.lockVideo(ctx, tx, p.VideoID, StatusScanning)

	if err != nil {
		if errors.Is(err, ErrWrongState) {
			s.log.Warn("late or duplicate scan result discarded", "videoId", p.VideoID, "result", p.Result, "currentStatus", v.Status)
			return nil
		}

		return err
	}

	switch p.Result {
	case contracts.ScanClean:
		if _, err := tx.Exec(ctx, `UPDATE videos SET status=$2, scan_deadline=NULL, updated_at=now() WHERE id=$1`,
			v.ID, StatusInReview); err != nil {
			return err
		}

		s.log.Info("scan clean, waiting for human review", "videoId", v.ID, "scanner", p.ScannerID)
		return addHistory(ctx, tx, v.ID, StatusInReview, "sem vírus ("+p.ScannerID+"), aguardando revisão humana")
	case contracts.ScanInfected:
		return s.reject(ctx, tx, v, StatusRejected, contracts.ReasonVirusFound, p.Detail)
	default:
		return s.reject(ctx, tx, v, StatusRejected, contracts.ReasonScanError, p.Detail)
	}
}

// Passo 3 (timeout): chamado periodicamente; rejeita vídeos cujo scan passou do prazo.
func (s *Saga) ExpireScans(ctx context.Context) {
	for {
		var expired bool
		err := postgres.InTx(ctx, s.db, func(tx pgx.Tx) error {
			v, err := scanVideo(tx.QueryRow(ctx, `SELECT `+videoColumns+` FROM videos
			    WHERE status=$1 AND scan_deadline < now() LIMIT 1 FOR UPDATE SKIP LOCKED`, StatusScanning))

			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}

			if err != nil {
				return err
			}

			expired = true
			s.log.Warn("scan timed out, compensating", "videoId", v.ID)
			return s.reject(ctx, tx, v, StatusRejected, contracts.ReasonScanTimeout,
				fmt.Sprintf("scan não respondeu em %s", s.scanTimeout))
		})

		if err != nil {
			s.log.Error("expire scans failed", "err", err)
			return
		}

		if !expired {
			return
		}
	}
}

// Passo 4: decisão do avaliador humano (chamado pela API da página de revisão).
func (s *Saga) Review(ctx context.Context, videoID string, approved bool, reason, reviewer string) error {
	return postgres.InTx(ctx, s.db, func(tx pgx.Tx) error {
		v, err := s.lockVideo(ctx, tx, videoID, StatusInReview)

		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `UPDATE videos SET reviewed_by=$2 WHERE id=$1`, v.ID, reviewer); err != nil {
			return err
		}

		if !approved {
			return s.reject(ctx, tx, v, StatusRejected, contracts.ReasonReviewRejected, reason)
		}

		return s.publish(ctx, tx, v, reviewer)
	})
}

// Passo 5: sai da quarentena e fica público. VideoPublished tem vários
// interessados: notification-service (dono + seguidores) e quota-service
// (confirma a reserva).
func (s *Saga) publish(ctx context.Context, tx pgx.Tx, v Video, reviewer string) error {
	if err := s.store.Move(ctx, s.stagingBucket, v.StorageKey, s.publicBucket, v.StorageKey); err != nil {
		return fmt.Errorf("promote to public bucket: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE videos SET status=$2, updated_at=now() WHERE id=$1`, v.ID, StatusPublished); err != nil {
		return err
	}

	if err := addHistory(ctx, tx, v.ID, StatusPublished, "aprovado por "+reviewer); err != nil {
		return err
	}

	s.log.Info("video published", "videoId", v.ID, "reviewer", reviewer)
	return postgres.Enqueue(ctx, tx, contracts.TypeVideoPublished, v.ID, contracts.VideoPublished{
		VideoID: v.ID, OwnerID: v.OwnerID, OwnerName: v.OwnerName, Title: v.Title,
	})
}

// reject é a compensação: marca o vídeo como rejeitado, apaga o arquivo da
// quarentena e publica VideoRejected (libera cota + notifica o dono).
func (s *Saga) reject(ctx context.Context, tx pgx.Tx, v Video, status, reason, detail string) error {
	if _, err := tx.Exec(ctx, `UPDATE videos SET status=$2, reason=$3, detail=$4, scan_deadline=NULL, updated_at=now() WHERE id=$1`,
		v.ID, status, reason, detail); err != nil {
		return err
	}

	if err := addHistory(ctx, tx, v.ID, status, reason+": "+detail); err != nil {
		return err
	}

	// Efeito externo dentro da transação: tem prazo curto e é best-effort, para que um storage
	// fora do ar não segure o lock do vídeo nem impeça a compensação (F6).
	deleteCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := s.store.Delete(deleteCtx, s.stagingBucket, v.StorageKey); err != nil {
		s.log.Error("could not delete staged file", "videoId", v.ID, "err", err)
	}

	s.log.Warn("video rejected (compensation)", "videoId", v.ID, "reason", reason, "detail", detail)
	return postgres.Enqueue(ctx, tx, contracts.TypeVideoRejected, v.ID, contracts.VideoRejected{
		VideoID: v.ID, OwnerID: v.OwnerID, Title: v.Title, Reason: reason, Detail: detail,
	})
}

// lockVideo trava a linha do vídeo e confere se ele está no estado esperado.
func (s *Saga) lockVideo(ctx context.Context, tx pgx.Tx, id, expected string) (Video, error) {
	v, err := scanVideo(tx.QueryRow(ctx, `SELECT `+videoColumns+` FROM videos WHERE id=$1 FOR UPDATE`, id))

	if errors.Is(err, pgx.ErrNoRows) {
		return v, fmt.Errorf("%w: video %s not found", ErrWrongState, id)
	}

	if err != nil {
		return v, err
	}

	if v.Status != expected {
		return v, fmt.Errorf("%w: video %s is %s, expected %s", ErrWrongState, id, v.Status, expected)
	}

	return v, nil
}

func ignoreWrongState(log *slog.Logger, err error, event, videoID string) error {
	if errors.Is(err, ErrWrongState) {
		log.Warn("event ignored by state guard", "event", event, "videoId", videoID, "err", err)
		return nil
	}

	return err
}
