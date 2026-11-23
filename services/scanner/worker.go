package main

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
	"streamhub/libs/storage"
	"streamhub/scanner/engine"
)

type ObjectReader interface {
	Open(context.Context, string, string) (io.ReadCloser, error)
}

type Publisher interface {
	Publish(context.Context, messaging.Envelope) error
}

type Worker struct {
	store     ObjectReader
	engine    engine.Engine
	publisher Publisher
	log       *slog.Logger
	id        string
}

func NewWorker(store ObjectReader, engine engine.Engine, publisher Publisher, log *slog.Logger, id string) *Worker {
	return &Worker{store: store, engine: engine, publisher: publisher, log: log, id: id}
}

func (w *Worker) Handle(ctx context.Context, env messaging.Envelope) error {
	var req contracts.ScanRequested

	if err := env.Decode(&req); err != nil {
		return err
	}

	w.log.Info("scanning", "videoId", req.VideoID, "engine", w.engine.Name())

	result := contracts.VideoScanned{VideoID: req.VideoID, ScannerID: w.id, Result: contracts.ScanClean}

	verdict, scanErr := scan(ctx, w.store, w.engine, req)

	switch {
	case scanErr != nil:
		result.Result, result.Detail = contracts.ScanError, scanErr.Error()
	case verdict.Infected:
		result.Result, result.Detail = contracts.ScanInfected, verdict.Detail
	}

	out, err := messaging.NewEnvelope(contracts.TypeVideoScanned, env.CorrelationID, result)

	if err != nil {
		return err
	}

	if err := w.publisher.Publish(ctx, out); err != nil {
		return err // sem ack: a mensagem volta para a fila
	}

	w.log.Info("scan finished", "videoId", req.VideoID, "result", result.Result, "detail", result.Detail)
	return nil
}

func scan(ctx context.Context, store ObjectReader, eng engine.Engine, req contracts.ScanRequested) (engine.Verdict, error) {
	f, err := store.Open(ctx, req.Bucket, req.Key)

	if errors.Is(err, storage.ErrNotFound) {
		return engine.Verdict{}, errors.New("arquivo não encontrado na quarentena")
	}

	if err != nil {
		return engine.Verdict{}, err
	}

	defer f.Close()
	return eng.Scan(ctx, f)
}
