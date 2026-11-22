package main

import (
	"context"
	"log/slog"
	"time"

	"streamhub/libs/postgres"
	"streamhub/libs/storage"
)

type VideoWorkflow interface {
	Start(context.Context, Video) error
	Review(context.Context, string, bool, string, string) error
}

type SagaOptions struct {
	StagingBucket string
	PublicBucket  string
	ScanTimeout   time.Duration
}

func NewSaga(db postgres.Database, store storage.Storage, options SagaOptions, logger *slog.Logger) *Saga {
	return &Saga{db: db, store: store, stagingBucket: options.StagingBucket,
		publicBucket: options.PublicBucket, scanTimeout: options.ScanTimeout, log: logger}
}

func NewAPI(repository VideoRepository, workflow VideoWorkflow, store storage.Storage, options SagaOptions) *API {
	return &API{repository: repository, workflow: workflow, store: store,
		stagingBucket: options.StagingBucket, publicBucket: options.PublicBucket}
}
