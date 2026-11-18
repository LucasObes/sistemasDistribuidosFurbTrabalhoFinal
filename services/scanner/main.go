// scanner-service: consome ScanRequested, analisa o arquivo da quarentena e
// publica VideoScanned. Roda com várias réplicas na mesma fila (R4/F8).
//
// Ele não tem banco: é stateless. Se morrer no meio (F2), a mensagem sem ack
// volta para a fila e outra réplica processa. Se o resultado sair duplicado,
// o video-service descarta pela guarda de estado + inbox.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
	"streamhub/libs/storage"

	"streamhub/scanner/engine"
)

func main() {
	hostname, _ := os.Hostname()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", "scanner", "replica", hostname))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := storage.NewFromEnv(ctx, os.Getenv)
	if err != nil {
		slog.Error("storage", "err", err)
		os.Exit(1)
	}
	eng, err := engine.NewFromEnv(os.Getenv)
	if err != nil {
		slog.Error("engine", "err", err)
		os.Exit(1)
	}
	bus, err := messaging.NewBusFromEnv(os.Getenv)
	if err != nil {
		slog.Error("broker", "err", err)
		os.Exit(1)
	}
	defer bus.Close()

	handler := func(ctx context.Context, env messaging.Envelope) error {
		var req contracts.ScanRequested
		if err := env.Decode(&req); err != nil {
			return err
		}
		slog.Info("scanning", "videoId", req.VideoID, "engine", eng.Name())

		result := contracts.VideoScanned{VideoID: req.VideoID, ScannerID: hostname, Result: contracts.ScanClean}
		verdict, scanErr := scan(ctx, store, eng, req)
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
		if err := bus.Publish(ctx, out); err != nil {
			return err // sem ack: a mensagem volta para a fila
		}
		slog.Info("scan finished", "videoId", req.VideoID, "result", result.Result, "detail", result.Detail)
		return nil
	}

	go func() {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})
		_ = http.ListenAndServe(":8090", mux)
	}()

	slog.Info("scanner started", "engine", eng.Name())
	// prefetch 1: cada réplica pega uma mensagem por vez, dividindo a carga.
	bus.Consume(ctx, envOr("SCANNER_QUEUE", "scanner.scan-requested"), 1, handler)
}

func scan(ctx context.Context, store storage.Storage, eng engine.Engine, req contracts.ScanRequested) (engine.Verdict, error) {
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

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
