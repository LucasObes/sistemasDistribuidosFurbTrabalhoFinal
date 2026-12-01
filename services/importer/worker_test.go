package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
)

type repositoryProbe struct {
	ImportJobStore
	attempts          int
	startError        error
	completed, failed string
}

func (r *repositoryProbe) StartAttempt(context.Context, string) (int, error) {
	return r.attempts, r.startError
}

func (r *repositoryProbe) Uploading(context.Context, string, string) error { return nil }

func (r *repositoryProbe) Complete(_ context.Context, _, video string) error {
	r.completed = video
	return nil
}

func (r *repositoryProbe) Fail(_ context.Context, _, reason string) error {
	r.failed = reason
	return nil
}

type downloadProbe struct {
	called bool
	err    error
}

func (d *downloadProbe) Download(context.Context, string, string, string, func(float64)) (string, string, error) {
	d.called = true
	return "video.mp4", "Title", d.err
}

type uploadProbe struct{}

func (uploadProbe) Upload(context.Context, contracts.ImportRequested, string, string) (string, error) {
	return "video-id", nil
}

func TestWorkerRetriesAndTerminalStates(t *testing.T) {
	for _, test := range []struct {
		name                            string
		attempts                        int
		startErr, downloadErr           error
		retry, failed, complete, called bool
	}{
		{name: "success", attempts: 1, complete: true, called: true},
		{name: "duplicate", startErr: ErrImportNotFound},
		{name: "transient", attempts: 1, downloadErr: errors.New("offline"), retry: true, called: true},
		{name: "permanent", attempts: 1, downloadErr: permanentError{"private"}, failed: true, called: true},
		{name: "exhausted", attempts: 3, downloadErr: errors.New("offline"), failed: true, called: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &repositoryProbe{attempts: test.attempts, startError: test.startErr}

			downloader := &downloadProbe{err: test.downloadErr}

			worker := NewWorker(repo, downloader, uploadProbe{}, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
			envelope, _ := messaging.NewEnvelope(contracts.TypeImportRequested, "id", contracts.ImportRequested{ImportID: "id", URL: "https://youtu.be/test", OwnerID: 1, OwnerName: "user"})

			err := worker.Handle(context.Background(), envelope)

			if (err != nil) != test.retry || (repo.failed != "") != test.failed || (repo.completed != "") != test.complete || downloader.called != test.called {
				t.Fatalf("result err=%v, repo=%+v, downloader=%+v", err, repo, downloader)
			}
		})
	}
}

func TestHTTPUploaderPreservesIdempotencyAndIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") != "import-id" || r.Header.Get("X-User-Id") != "42" {
			t.Error("missing identity or idempotency headers")
		}

		if err := r.ParseMultipartForm(1024); err != nil {
			t.Error(err)
		}

		defer r.MultipartForm.RemoveAll()

		if r.FormValue("title") != "Title" {
			t.Error("missing title")
		}

		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"id":"video-id"}`))
	}))

	defer server.Close()
	path := filepath.Join(t.TempDir(), "test.mp4")

	if err := os.WriteFile(path, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}

	uploader := NewHTTPVideoUploader(server.Client(), server.URL)
	id, err := uploader.Upload(context.Background(), contracts.ImportRequested{ImportID: "import-id", OwnerID: 42, OwnerName: "user"}, "Title", path)

	if err != nil || id != "video-id" {
		t.Fatalf("upload: %s, %v", id, err)
	}
}
