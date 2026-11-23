package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"streamhub/libs/config"
	"streamhub/libs/httpserver"
	"streamhub/libs/messaging"
	"streamhub/libs/postgres"
	"streamhub/libs/storage"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", "video"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Connect(ctx, mustEnv("DATABASE_URL"), schema)

	if err != nil {
		slog.Error("database startup failed", "err", err)
		return
	}

	defer db.Close()

	store, err := storage.NewFromEnv(ctx, os.Getenv)

	if err != nil {
		slog.Error("storage", "err", err)
		os.Exit(1)
	}

	bus, err := messaging.NewBusFromEnv(os.Getenv)

	if err != nil {
		slog.Error("broker", "err", err)
		os.Exit(1)
	}

	defer bus.Close()

	timeoutSec, err := config.PositiveInt(os.Getenv, "SCAN_TIMEOUT_SECONDS", 60)

	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(1)
	}

	options := SagaOptions{StagingBucket: envOr("STAGING_BUCKET", "staging"),
		PublicBucket: envOr("PUBLIC_BUCKET", "videos"), ScanTimeout: time.Duration(timeoutSec) * time.Second}

	saga := NewSaga(db, store, options, slog.Default())

	go postgres.RunOutboxRelay(ctx, db, bus)
	go bus.Consume(ctx, envOr("VIDEO_QUEUE", "video.events"), 10, saga.HandleMessage)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				saga.ExpireScans(ctx)
			}
		}
	}()

	mux := http.NewServeMux()
	NewAPI(NewVideoRepository(db), saga, store, options).routes(mux)

	if ms, ok := store.(storage.MediaServer); ok {
		mux.Handle("GET /media/{bucket}/{key}", ms.MediaHandler())
	}

	addr := ":" + envOr("PORT", "8081")
	srv := &http.Server{Addr: addr, Handler: mux}

	slog.Info("video-service listening", "addr", addr, "scanTimeout", saga.scanTimeout)

	if err := httpserver.Run(ctx, srv); err != nil && err != http.ErrServerClosed {
		slog.Error("http server", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}

func mustEnv(key string) string {
	v := os.Getenv(key)

	if v == "" {
		slog.Error("missing required env var", "key", key)
		os.Exit(1)
	}

	return v
}
