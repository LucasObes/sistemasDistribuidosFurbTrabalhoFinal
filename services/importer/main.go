// importer-service: importa vídeos do YouTube (ou outro link suportado) para a plataforma.
//
//	POST /imports ──► linha QUEUED + ImportRequested (outbox) ──► 202
//	                                   │
//	                                   ▼ fila importer.import-requested
//	worker: DOWNLOADING (yt-dlp, melhor qualidade) ──► UPLOADING (POST /videos no video-service) ──► DONE
//
// O vídeo importado entra pelo MESMO caminho de um upload manual: quarentena,
// cota, antivírus e revisão humana. O importer não sabe nada da saga do vídeo.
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
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", "importer"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db := postgres.Connect(ctx, mustEnv("DATABASE_URL"), schema)
	defer db.Close()

	bus, err := messaging.NewBusFromEnv(os.Getenv)
	if err != nil {
		slog.Error("broker", "err", err)
		os.Exit(1)
	}
	defer bus.Close()

	timeoutMin, _ := strconv.Atoi(envOr("IMPORT_TIMEOUT_MINUTES", "20"))
	w := &Worker{
		db:          db,
		videoAPI:    envOr("VIDEO_API_URL", "http://video:8081"),
		maxFilesize: envOr("IMPORT_MAX_FILESIZE", "4G"),
		timeout:     time.Duration(timeoutMin) * time.Minute,
	}

	go postgres.RunOutboxRelay(ctx, db, bus)
	// Cada Consume abre a própria conexão com prefetch 1: N workers = N downloads em paralelo.
	workers, _ := strconv.Atoi(envOr("IMPORT_WORKERS", "2"))
	for range max(workers, 1) {
		go bus.Consume(ctx, envOr("IMPORTER_QUEUE", "importer.import-requested"), 1, w.Handle)
	}

	mux := http.NewServeMux()
	(&API{db: db}).routes(mux)

	addr := ":" + envOr("PORT", "8084")
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("importer listening", "addr", addr, "workers", workers, "timeout", w.timeout)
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
