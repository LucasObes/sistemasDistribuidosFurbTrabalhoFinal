package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Status de uma importação: QUEUED → DOWNLOADING → UPLOADING → DONE | FAILED.
const (
	StatusQueued      = "QUEUED"
	StatusDownloading = "DOWNLOADING"
	StatusUploading   = "UPLOADING"
	StatusDone        = "DONE"
	StatusFailed      = "FAILED"
)

// Outbox e inbox vêm de libs/go/postgres.
const schema = `
CREATE TABLE IF NOT EXISTS imports (
    id         UUID PRIMARY KEY,
    owner_id   BIGINT NOT NULL,
    owner_name TEXT NOT NULL,
    url        TEXT NOT NULL,
    title      TEXT,
    status     TEXT NOT NULL,
    progress   REAL NOT NULL DEFAULT 0,
    error      TEXT,
    video_id   UUID,
    attempts   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS imports_owner_idx ON imports(owner_id);
`

type Import struct {
	ID        string    `json:"id"`
	OwnerID   int64     `json:"ownerId"`
	OwnerName string    `json:"ownerName"`
	URL       string    `json:"url"`
	Title     *string   `json:"title"`
	Status    string    `json:"status"`
	Progress  float32   `json:"progress"`
	Error     *string   `json:"error"`
	VideoID   *string   `json:"videoId"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const importColumns = `id::text, owner_id, owner_name, url, title, status, progress, error, video_id::text, attempts, created_at, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanImport(row rowScanner) (Import, error) {
	var i Import
	err := row.Scan(&i.ID, &i.OwnerID, &i.OwnerName, &i.URL, &i.Title, &i.Status, &i.Progress,
		&i.Error, &i.VideoID, &i.Attempts, &i.CreatedAt, &i.UpdatedAt)
	return i, err
}

func getImport(ctx context.Context, db *pgxpool.Pool, id string) (Import, error) {
	return scanImport(db.QueryRow(ctx, `SELECT `+importColumns+` FROM imports WHERE id = $1`, id))
}
