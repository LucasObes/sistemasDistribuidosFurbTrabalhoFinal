package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"streamhub/libs/contracts"
)

// API interna, chamada pelo web (PHP), igual ao video-service: o usuário
// autenticado chega nos headers X-User-Id / X-User-Name.
type API struct {
	repository ImportRepository
}

func NewAPI(repository ImportRepository) *API { return &API{repository: repository} }

func (a *API) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /imports", a.create)
	mux.HandleFunc("GET /imports", a.list)
	mux.HandleFunc("GET /imports/{id}", a.get)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := a.repository.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "error": err.Error()})

			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}

var allowedHosts = map[string]bool{
	"youtube.com": true, "www.youtube.com": true, "m.youtube.com": true,
	"music.youtube.com": true, "youtu.be": true,
}

// POST /imports {"url": "...", "title": "opcional"} → 202 + id. O download roda no worker.
func (a *API) create(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := strconv.ParseInt(r.Header.Get("X-User-Id"), 10, 64)
	ownerName := r.Header.Get("X-User-Name")

	if ownerID <= 0 || ownerName == "" {
		writeError(w, http.StatusUnauthorized, "X-User-Id and X-User-Name headers are required")
		return
	}

	var body struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	body.URL, body.Title = strings.TrimSpace(body.URL), strings.TrimSpace(body.Title)
	u, err := url.Parse(body.URL)

	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !allowedHosts[strings.ToLower(u.Hostname())] {
		writeError(w, http.StatusBadRequest, "o link precisa ser do YouTube (youtube.com ou youtu.be)")
		return
	}

	id := uuid.NewString()
	err = a.repository.Create(r.Context(), contracts.ImportRequested{
		ImportID: id, URL: body.URL, OwnerID: ownerID, OwnerName: ownerName, Title: body.Title,
	})

	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not register import")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"id": id, "status": StatusQueued, "statusUrl": "/imports/" + id})
}

// GET /imports?ownerId=1 → últimas 50 importações (do usuário, se informado).
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	list, err := a.repository.List(r.Context(), r.URL.Query().Get("ownerId"))

	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, list)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	i, err := a.repository.Get(r.Context(), r.PathValue("id"))

	if errors.Is(err, ErrImportNotFound) {
		writeError(w, http.StatusNotFound, "import not found")
		return
	}

	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, i)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
