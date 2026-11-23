// Package postgres reúne o que todo serviço Go com banco precisa para mensageria
// confiável: inbox (idempotência, R1) e outbox (publicar só o que foi commitado).
package postgres

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"streamhub/libs/messaging"
)

// MessagingSchema cria as tabelas de outbox e inbox. Connect aplica junto com o schema do serviço.
const MessagingSchema = `
-- Outbox: eventos gravados na MESMA transação da mudança de estado.
-- Um relay publica no broker depois (se o broker cair, eles esperam aqui).
CREATE TABLE IF NOT EXISTS outbox (
    id           BIGSERIAL PRIMARY KEY,
    message_id   TEXT NOT NULL UNIQUE,
    type         TEXT NOT NULL,
    envelope     JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ
);

-- Inbox: messageIds já processados (idempotência, R1).
CREATE TABLE IF NOT EXISTS processed_messages (
    message_id   TEXT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

// Connect espera o banco ficar disponível e aplica o schema do serviço + MessagingSchema.
func Connect(ctx context.Context, url, schema string) (*pgxpool.Pool, error) {
	for {
		pool, err := pgxpool.New(ctx, url)

		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				if _, err = pool.Exec(ctx, schema+MessagingSchema); err == nil {
					return pool, nil
				}
			}

			pool.Close()
		}

		slog.Warn("database not ready, retrying in 2s", "err", err)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func InTx(ctx context.Context, db Beginner, fn func(tx pgx.Tx) error) error {
	tx, err := db.Begin(ctx)

	if err != nil {
		return err
	}

	defer tx.Rollback(ctx)

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// MarkProcessed grava o messageId no inbox. Retorna false se ele já tinha
// sido processado (mensagem duplicada): nesse caso o efeito não é reaplicado.
func MarkProcessed(ctx context.Context, tx pgx.Tx, messageID string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO processed_messages(message_id) VALUES ($1) ON CONFLICT DO NOTHING`, messageID)

	if err != nil {
		return false, err
	}

	return tag.RowsAffected() == 1, nil
}

// Enqueue grava um evento no outbox dentro da transação corrente.
func Enqueue(ctx context.Context, tx pgx.Tx, eventType, correlationID string, payload any) error {
	env, err := messaging.NewEnvelope(eventType, correlationID, payload)

	if err != nil {
		return err
	}

	body, err := json.Marshal(env)

	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `INSERT INTO outbox(message_id, type, envelope) VALUES ($1, $2, $3)`, env.MessageID, env.Type, body)
	return err
}

// RunOutboxRelay publica os eventos pendentes do outbox. Se o broker estiver
// fora, Publish falha, a transação é desfeita e tudo é tentado de novo depois:
// quando o broker volta, o outbox "drena" (F6).
func RunOutboxRelay(ctx context.Context, db Database, bus messaging.Bus) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		for {
			n, err := relayBatch(ctx, db, bus)

			if err != nil {
				slog.Warn("outbox relay: publish failed, will retry", "err", err)
				break
			}

			if n == 0 {
				break
			}
		}
	}
}

func relayBatch(ctx context.Context, db Database, bus messaging.Bus) (int, error) {
	published := 0
	err := InTx(ctx, db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, envelope FROM outbox WHERE published_at IS NULL
                                    ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED`)

		if err != nil {
			return err
		}

		type item struct {
			id  int64
			env messaging.Envelope
		}

		var items []item

		for rows.Next() {
			var it item
			var raw []byte

			if err := rows.Scan(&it.id, &raw); err != nil {
				return err
			}

			if err := json.Unmarshal(raw, &it.env); err != nil {
				return err
			}

			items = append(items, it)
		}

		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}

		rows.Close()

		for _, it := range items {
			pubCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := bus.Publish(pubCtx, it.env)
			cancel()

			if err != nil {
				if published > 0 {
					return nil // confirma os que já foram publicados
				}

				return err
			}

			if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = $1`, it.id); err != nil {
				return err
			}

			slog.Info("event published", "type", it.env.Type, "messageId", it.env.MessageID, "correlationId", it.env.CorrelationID)
			published++
		}

		return nil
	})

	return published, err
}
