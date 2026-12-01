// scanner-service: consome ScanRequested, analisa o arquivo da quarentena e
// publica VideoScanned. Roda com várias réplicas na mesma fila (R4/F8).
//
// Ele não tem banco: é stateless. Se morrer no meio (F2), a mensagem sem ack
// volta para a fila e outra réplica processa. Se o resultado sair duplicado,
// o video-service descarta pela guarda de estado + inbox.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"streamhub/libs/httpserver"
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

	worker := NewWorker(store, eng, bus, slog.Default(), hostname)
	go bus.Consume(ctx, envOr("SCANNER_QUEUE", "scanner.scan-requested"), 1, worker.Handle)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	slog.Info("scanner started", "engine", eng.Name())

	if err := httpserver.Run(ctx, &http.Server{Addr: ":8090", Handler: mux}); err != nil {
		slog.Error("health server", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}
