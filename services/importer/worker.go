package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
)

// Depois de tantas tentativas com erro transitório (ex.: video-service fora), desiste.
const maxAttempts = 3

type Worker struct {
	repository ImportJobStore
	downloader Downloader
	uploader   VideoUploader
	timeout    time.Duration
	log        *slog.Logger
}

func NewWorker(repository ImportJobStore, downloader Downloader, uploader VideoUploader, timeout time.Duration, log *slog.Logger) *Worker {
	return &Worker{repository: repository, downloader: downloader, uploader: uploader, timeout: timeout, log: log}
}

// permanentError: não adianta tentar de novo (vídeo privado, link inválido, 4xx...).
type permanentError struct{ msg string }

func (e permanentError) Error() string { return e.msg }

// Handle consome ImportRequested. Erro de volta = mensagem reentregue (at-least-once);
// o status da importação é a guarda contra duplicata, e o Idempotency-Key no upload
// garante que uma reentrega depois do upload não cria um segundo vídeo.
func (w *Worker) Handle(ctx context.Context, env messaging.Envelope) error {
	var req contracts.ImportRequested

	if err := env.Decode(&req); err != nil {
		return err
	}

	log := w.log.With("importId", req.ImportID, "correlationId", env.CorrelationID)

	attempts, err := w.repository.StartAttempt(ctx, req.ImportID)

	if errors.Is(err, ErrImportNotFound) {
		log.Info("import already finished or unknown, duplicate ignored")
		return nil
	}

	if err != nil {
		return err
	}

	log.Info("import started", "url", req.URL, "attempt", attempts)

	jobCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "import-")

	if err != nil {
		return err
	}

	defer os.RemoveAll(dir)

	videoID, err := w.run(jobCtx, req, dir)

	switch {
	case err == nil:
		err = w.repository.Complete(ctx, req.ImportID, videoID)
		log.Info("import done", "videoId", videoID)
		return err
	case ctx.Err() != nil:
		return ctx.Err() // serviço desligando: sem ack, outra réplica retoma
	case errors.As(err, new(permanentError)), errors.Is(jobCtx.Err(), context.DeadlineExceeded), attempts >= maxAttempts:
		log.Warn("import failed", "err", err)
		dbErr := w.repository.Fail(ctx, req.ImportID, truncate(err.Error(), 500))
		return dbErr
	default:
		return err // transitório: reentrega
	}
}

func (w *Worker) run(ctx context.Context, req contracts.ImportRequested, dir string) (string, error) {
	file, ytTitle, err := w.downloader.Download(ctx, req.ImportID, req.URL, dir, func(progress float64) {
		if err := w.repository.Progress(ctx, req.ImportID, progress); err != nil {
			w.log.Warn("progress update failed", "err", err)
		}
	})

	if err != nil {
		return "", err
	}

	title := req.Title

	if title == "" {
		title = ytTitle
	}

	if title == "" {
		title = filepath.Base(file)
	}

	if err := w.repository.Uploading(ctx, req.ImportID, title); err != nil {
		return "", err
	}

	return w.uploader.Upload(ctx, req, title, file)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[:n]
}
