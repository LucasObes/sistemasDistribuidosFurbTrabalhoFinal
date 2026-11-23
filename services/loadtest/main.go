package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

//go:embed public/*
var public embed.FS

func routes(monitor *Monitor, runner *Runner) http.Handler {
	mux := http.NewServeMux()
	respond := func(w http.ResponseWriter, status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { respond(w, http.StatusOK, monitor.Snapshot()) })

	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="streamhub-loadtest.json"`)
		respond(w, http.StatusOK, monitor.Snapshot())
	})

	mux.HandleFunc("POST /api/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Loadtest-Request") != "1" {
			respond(w, http.StatusForbidden, map[string]string{"error": "Requisição inválida"})

			return
		}

		var profile Profile
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(&profile); err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"error": "Perfil inválido"})

			return
		}

		state := monitor.Snapshot()

		if len(state.Errors) > 0 || state.Sample.Time.IsZero() || time.Since(state.Sample.Time) > 30*time.Second {
			respond(w, http.StatusServiceUnavailable, map[string]string{"error": "Aguarde uma coleta completa e atualizada da infraestrutura"})

			return
		}

		if err := runner.Start(profile); err != nil {
			respond(w, http.StatusConflict, map[string]string{"error": err.Error()})

			return
		}

		respond(w, http.StatusAccepted, runner.Snapshot())
	})

	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Loadtest-Request") != "1" {
			respond(w, http.StatusForbidden, map[string]string{"error": "Requisição inválida"})

			return
		}

		runner.Stop()
		respond(w, http.StatusOK, map[string]string{"status": "Novos envios interrompidos; acompanhando os já aceitos"})
	})

	files, _ := fs.Sub(public, "public")
	mux.Handle("GET /", http.FileServer(http.FS(files)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; object-src 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func main() {
	c, err := loadConfig()

	if err != nil {
		slog.Error("configuration", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sdk, err := config.LoadDefaultConfig(ctx, config.WithRegion(c.Region))

	if err != nil {
		slog.Error("AWS configuration", "err", err)
		os.Exit(1)
	}

	ec := ecs.NewFromConfig(sdk, func(o *ecs.Options) { o.BaseEndpoint = aws.String(c.Endpoint) })

	sq := sqs.NewFromConfig(sdk, func(o *sqs.Options) { o.BaseEndpoint = aws.String(c.Endpoint) })

	client := &http.Client{Timeout: 15 * time.Second}

	runner := NewRunner(ctx, client, c.Target)
	monitor := NewMonitor(c, ec, sq, NewDockerMonitor(c.Socket, c.Network), runner)
	go monitor.Watch(ctx)
	server := &http.Server{Addr: c.Listen, Handler: routes(monitor, runner), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	slog.Info("load test dashboard listening", "addr", c.Listen, "target", c.Target)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("HTTP server", "err", err)
		os.Exit(1)
	}
}
