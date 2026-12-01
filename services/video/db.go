package main

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Tabelas do serviço; outbox e inbox vêm de libs/go/postgres.
const schema = `
CREATE TABLE IF NOT EXISTS videos (
    id            UUID PRIMARY KEY,
    owner_id      BIGINT NOT NULL,
    owner_name    TEXT NOT NULL,
    title         TEXT NOT NULL,
    file_name     TEXT NOT NULL,
    content_type  TEXT NOT NULL,
    size_bytes    BIGINT NOT NULL,
    storage_key   TEXT NOT NULL,
    status        TEXT NOT NULL,
    reason        TEXT,
    detail        TEXT,
    scan_deadline TIMESTAMPTZ,
    reviewed_by   TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS videos_owner_idx ON videos(owner_id);
CREATE INDEX IF NOT EXISTS videos_status_idx ON videos(status);
-- Header Idempotency-Key do upload: o mesmo pedido repetido não cria um segundo vídeo.
ALTER TABLE videos ADD COLUMN IF NOT EXISTS idempotency_key TEXT UNIQUE;

-- Linha do tempo de cada vídeo: útil para mostrar a saga na apresentação.
CREATE TABLE IF NOT EXISTS video_history (
    id         BIGSERIAL PRIMARY KEY,
    video_id   UUID NOT NULL,
    status     TEXT NOT NULL,
    note       TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

func addHistory(ctx context.Context, tx pgx.Tx, videoID, status, note string) error {
	_, err := tx.Exec(ctx, `INSERT INTO video_history(video_id, status, note) VALUES ($1, $2, $3)`, videoID, status, note)
	return err
}
