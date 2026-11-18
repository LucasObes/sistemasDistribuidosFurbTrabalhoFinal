package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// API interna, chamada pelo web (PHP). O usuário autenticado chega nos
// headers X-User-Id / X-User-Name (o web é quem faz o login).
type API struct {
	saga *Saga
}

func (a *API) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /videos", a.upload)
	mux.HandleFunc("GET /videos", a.list)
	mux.HandleFunc("GET /videos/{id}", a.get)
	mux.HandleFunc("GET /videos/{id}/preview", a.preview)
	mux.HandleFunc("POST /videos/{id}/review", a.review)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := a.saga.db.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}

// POST /videos (multipart: file, title) → 202 Accepted + id (R3).
func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := strconv.ParseInt(r.Header.Get("X-User-Id"), 10, 64)
	ownerName := r.Header.Get("X-User-Name")
	if ownerID <= 0 || ownerName == "" {
		writeError(w, http.StatusUnauthorized, "X-User-Id and X-User-Name headers are required")
		return
	}
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if existing, ok := a.findByIdempotencyKey(r, idemKey); ok {
		slog.Info("duplicate upload ignored (idempotency key)", "videoId", existing, "key", idemKey)
		writeJSON(w, http.StatusAccepted, map[string]string{"id": existing, "statusUrl": "/videos/" + existing})
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "field 'file' is required")
		return
	}
	defer file.Close()

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = header.Filename
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	id := uuid.NewString()
	v := Video{
		ID: id, OwnerID: ownerID, OwnerName: ownerName, Title: title,
		FileName: header.Filename, ContentType: contentType, SizeBytes: header.Size,
		StorageKey:     id + strings.ToLower(filepath.Ext(header.Filename)),
		IdempotencyKey: idemKey,
	}

	if err := a.saga.store.Put(r.Context(), a.saga.stagingBucket, v.StorageKey, file, header.Size, contentType); err != nil {
		slog.Error("upload to staging failed", "err", err)
		writeError(w, http.StatusBadGateway, "could not store file")
		return
	}
	if err := a.saga.Start(r.Context(), v); err != nil {
		_ = a.saga.store.Delete(r.Context(), a.saga.stagingBucket, v.StorageKey)
		// Corrida entre dois uploads com a mesma chave: o outro venceu, devolve o vídeo dele.
		if existing, ok := a.findByIdempotencyKey(r, v.IdempotencyKey); ok {
			writeJSON(w, http.StatusAccepted, map[string]string{"id": existing, "statusUrl": "/videos/" + existing})
			return
		}
		slog.Error("could not start saga", "err", err)
		writeError(w, http.StatusInternalServerError, "could not register video")
		return
	}
	slog.Info("video uploaded to staging", "videoId", id, "owner", ownerName, "size", header.Size)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id, "status": StatusPendingQuota, "statusUrl": "/videos/" + id})
}

// findByIdempotencyKey devolve o vídeo já criado com essa chave, se existir.
func (a *API) findByIdempotencyKey(r *http.Request, key string) (string, bool) {
	if key == "" {
		return "", false
	}
	var id string
	err := a.saga.db.QueryRow(r.Context(), `SELECT id::text FROM videos WHERE idempotency_key = $1`, key).Scan(&id)
	return id, err == nil
}

// GET /videos?ownerId=1 ou ?status=IN_REVIEW
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	q := `SELECT ` + videoColumns + ` FROM videos WHERE ($1::bigint = 0 OR owner_id = $1::bigint) AND ($2::text = '' OR status = $2::text)
	      ORDER BY created_at DESC LIMIT 200`
	ownerID, _ := strconv.ParseInt(r.URL.Query().Get("ownerId"), 10, 64)
	rows, err := a.saga.db.Query(r.Context(), q, ownerID, r.URL.Query().Get("status"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	videos := []Video{}
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		videos = append(videos, v)
	}
	writeJSON(w, http.StatusOK, videos)
}

// GET /videos/{id} → status do vídeo; se publicado, inclui a URL de reprodução.
func (a *API) get(w http.ResponseWriter, r *http.Request) {
	v, ok := a.load(w, r)
	if !ok {
		return
	}
	resp := map[string]any{"video": v}
	if v.Status == StatusPublished {
		url, err := a.saga.store.SignedURL(r.Context(), a.saga.publicBucket, v.StorageKey, 2*time.Hour)
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		resp["playbackUrl"] = url
	}
	writeJSON(w, http.StatusOK, resp)
}

// GET /videos/{id}/preview → URL temporária do arquivo em quarentena (só para o avaliador).
func (a *API) preview(w http.ResponseWriter, r *http.Request) {
	v, ok := a.load(w, r)
	if !ok {
		return
	}
	if v.Status != StatusInReview {
		writeError(w, http.StatusConflict, "video is not in review")
		return
	}
	url, err := a.saga.store.SignedURL(r.Context(), a.saga.stagingBucket, v.StorageKey, 30*time.Minute)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

// POST /videos/{id}/review {"approved": true|false, "reason": "...", "reviewer": "admin"}
func (a *API) review(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Approved bool   `json:"approved"`
		Reason   string `json:"reason"`
		Reviewer string `json:"reviewer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !body.Approved && strings.TrimSpace(body.Reason) == "" {
		writeError(w, http.StatusBadRequest, "reason is required when rejecting")
		return
	}
	err := a.saga.Review(r.Context(), r.PathValue("id"), body.Approved, body.Reason, body.Reviewer)
	if errors.Is(err, ErrWrongState) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *API) load(w http.ResponseWriter, r *http.Request) (Video, bool) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusNotFound, "video not found")
		return Video{}, false
	}
	v, err := scanVideo(a.saga.db.QueryRow(r.Context(), `SELECT `+videoColumns+` FROM videos WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "video not found")
		return v, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return v, false
	}
	return v, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
