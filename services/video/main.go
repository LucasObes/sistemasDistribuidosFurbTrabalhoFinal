package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"streamhub/libs/messaging"
	"streamhub/libs/postgres"
	"streamhub/libs/storage"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", "video"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db := postgres.Connect(ctx, mustEnv("DATABASE_URL"), schema)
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

	timeoutSec, _ := strconv.Atoi(envOr("SCAN_TIMEOUT_SECONDS", "60"))
	saga := &Saga{
		db:            db,
		store:         store,
		stagingBucket: envOr("STAGING_BUCKET", "staging"),
		publicBucket:  envOr("PUBLIC_BUCKET", "videos"),
		scanTimeout:   time.Duration(timeoutSec) * time.Second,
	}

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
	(&API{saga: saga}).routes(mux)
	if ms, ok := store.(storage.MediaServer); ok {
		mux.Handle("GET /media/{bucket}/{key}", ms.MediaHandler())
	}

	addr := ":" + envOr("PORT", "8081")
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("video-service listening", "addr", addr, "scanTimeout", saga.scanTimeout)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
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
