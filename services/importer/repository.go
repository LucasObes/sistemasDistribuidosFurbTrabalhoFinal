package main

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"streamhub/libs/contracts"
	"streamhub/libs/postgres"
)

var ErrImportNotFound = errors.New("import not found or already finished")

type ImportRepository interface {
	Create(context.Context, contracts.ImportRequested) error
	Get(context.Context, string) (Import, error)
	List(context.Context, string) ([]Import, error)
	Ping(context.Context) error
}

type ImportJobStore interface {
	StartAttempt(context.Context, string) (int, error)
	Progress(context.Context, string, float64) error
	Uploading(context.Context, string, string) error
	Complete(context.Context, string, string) error
	Fail(context.Context, string, string) error
}

type PostgresImportRepository struct{ db postgres.Database }

func NewImportRepository(db postgres.Database) *PostgresImportRepository {
	return &PostgresImportRepository{db: db}
}

func (r *PostgresImportRepository) Ping(ctx context.Context) error { return r.db.Ping(ctx) }

func (r *PostgresImportRepository) Create(ctx context.Context, req contracts.ImportRequested) error {
	return postgres.InTx(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO imports(id, owner_id, owner_name, url, title, status)
            VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)`, req.ImportID, req.OwnerID, req.OwnerName, req.URL, req.Title, StatusQueued)

		if err != nil {
			return err
		}

		return postgres.Enqueue(ctx, tx, contracts.TypeImportRequested, req.ImportID, req)
	})
}

func (r *PostgresImportRepository) Get(ctx context.Context, id string) (Import, error) {
	item, err := scanImport(r.db.QueryRow(ctx, `SELECT `+importColumns+` FROM imports WHERE id = $1`, id))

	if errors.Is(err, pgx.ErrNoRows) {
		return item, ErrImportNotFound
	}

	return item, err
}

func (r *PostgresImportRepository) List(ctx context.Context, owner string) ([]Import, error) {
	query := `SELECT ` + importColumns + ` FROM imports`
	var args []any

	if owner != "" {
		query += ` WHERE owner_id = $1`
		args = append(args, owner)
	}

	rows, err := r.db.Query(ctx, query+` ORDER BY created_at DESC LIMIT 50`, args...)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	imports := []Import{}

	for rows.Next() {
		item, err := scanImport(rows)

		if err != nil {
			return nil, err
		}

		imports = append(imports, item)
	}

	return imports, rows.Err()
}

func (r *PostgresImportRepository) StartAttempt(ctx context.Context, id string) (int, error) {
	var attempts int
	err := r.db.QueryRow(ctx, `UPDATE imports SET status = $2, attempts = attempts + 1,
        progress = 0, error = NULL, updated_at = now()
        WHERE id = $1 AND status NOT IN ($3, $4) RETURNING attempts`,
		id, StatusDownloading, StatusDone, StatusFailed).Scan(&attempts)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrImportNotFound
	}

	return attempts, err
}

func (r *PostgresImportRepository) Progress(ctx context.Context, id string, progress float64) error {
	_, err := r.db.Exec(ctx, `UPDATE imports SET progress = $2, updated_at = now() WHERE id = $1`, id, progress)
	return err
}

func (r *PostgresImportRepository) Uploading(ctx context.Context, id, title string) error {
	_, err := r.db.Exec(ctx, `UPDATE imports SET status = $2, progress = 100,
        title = COALESCE(title, $3), updated_at = now() WHERE id = $1`, id, StatusUploading, title)
	return err
}

func (r *PostgresImportRepository) Complete(ctx context.Context, id, videoID string) error {
	_, err := r.db.Exec(ctx, `UPDATE imports SET status = $2, video_id = $3, progress = 100,
        updated_at = now() WHERE id = $1`, id, StatusDone, videoID)
	return err
}

func (r *PostgresImportRepository) Fail(ctx context.Context, id, reason string) error {
	_, err := r.db.Exec(ctx, `UPDATE imports SET status = $2, error = $3,
        updated_at = now() WHERE id = $1`, id, StatusFailed, reason)
	return err
}
