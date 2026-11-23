package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"streamhub/libs/storage"
)

type videoRepositoryProbe struct {
	VideoRepository
	owner  int64
	status string
	err    error
}

func (r *videoRepositoryProbe) List(_ context.Context, owner int64, status string) ([]Video, error) {
	r.owner = owner
	r.status = status
	return []Video{}, r.err
}

func (r *videoRepositoryProbe) Get(context.Context, string) (Video, error) {
	return Video{ID: "00000000-0000-4000-8000-000000000001", Status: StatusPublished}, nil
}

type storageProbe struct{ storage.Storage }

func (storageProbe) SignedURL(context.Context, string, string, time.Duration) (string, error) {
	return "https://media/video", nil
}

func TestAPIQueriesInjectedRepository(t *testing.T) {
	repo := &videoRepositoryProbe{}

	api := NewAPI(repo, nil, nil, SagaOptions{})

	mux := http.NewServeMux()
	api.routes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/videos?ownerId=42&status=IN_REVIEW", nil))

	if response.Code != http.StatusOK || repo.owner != 42 || repo.status != StatusInReview {
		t.Fatalf("list: %d, %+v", response.Code, repo)
	}

	repo.err = errors.New("offline")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/videos", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected error, got %d", response.Code)
	}
}

func TestPublishedVideoIncludesPlaybackURL(t *testing.T) {
	api := NewAPI(&videoRepositoryProbe{}, nil, storageProbe{}, SagaOptions{PublicBucket: "videos"})

	mux := http.NewServeMux()
	api.routes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/videos/00000000-0000-4000-8000-000000000001", nil))
	var body struct {
		PlaybackURL string `json:"playbackUrl"`
	}

	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusOK || body.PlaybackURL != "https://media/video" {
		t.Fatalf("get: %d, %+v", response.Code, body)
	}
}
