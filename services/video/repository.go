package main

import (
	"context"

	"streamhub/libs/postgres"
)

// VideoRepository descreve somente as consultas usadas pelo transporte HTTP.
type VideoRepository interface {
	Get(context.Context, string) (Video, error)
	List(context.Context, int64, string) ([]Video, error)
	FindByIdempotencyKey(context.Context, string) (string, error)
	Ping(context.Context) error
}

type PostgresVideoRepository struct{ db postgres.Database }

func NewVideoRepository(db postgres.Database) *PostgresVideoRepository {
	return &PostgresVideoRepository{db: db}
}

func (r *PostgresVideoRepository) Ping(ctx context.Context) error { return r.db.Ping(ctx) }

func (r *PostgresVideoRepository) Get(ctx context.Context, id string) (Video, error) {
	return scanVideo(r.db.QueryRow(ctx, `SELECT `+videoColumns+` FROM videos WHERE id=$1`, id))
}

func (r *PostgresVideoRepository) FindByIdempotencyKey(ctx context.Context, key string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `SELECT id::text FROM videos WHERE idempotency_key = $1`, key).Scan(&id)

	return id, err
}

func (r *PostgresVideoRepository) List(ctx context.Context, ownerID int64, status string) ([]Video, error) {
	rows, err := r.db.Query(ctx, `SELECT `+videoColumns+` FROM videos
        WHERE ($1::bigint = 0 OR owner_id = $1::bigint) AND ($2::text = '' OR status = $2::text)
        ORDER BY created_at DESC LIMIT 200`, ownerID, status)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	videos := []Video{}

	for rows.Next() {
		video, err := scanVideo(rows)

		if err != nil {
			return nil, err
		}

		videos = append(videos, video)
	}

	return videos, rows.Err()
}
