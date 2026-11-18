package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"streamhub/libs/contracts"
	"streamhub/libs/postgres"
)

// API interna, chamada pelo web (PHP), igual ao video-service: o usuário
// autenticado chega nos headers X-User-Id / X-User-Name.
type API struct {
	db *pgxpool.Pool
}

func (a *API) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /imports", a.create)
	mux.HandleFunc("GET /imports", a.list)
	mux.HandleFunc("GET /imports/{id}", a.get)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := a.db.Ping(r.Context()); err != nil {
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
	err = postgres.InTx(r.Context(), a.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(),
			`INSERT INTO imports(id, owner_id, owner_name, url, title, status) VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)`,
			id, ownerID, ownerName, body.URL, body.Title, StatusQueued); err != nil {
			return err
		}
		return postgres.Enqueue(r.Context(), tx, contracts.TypeImportRequested, id, contracts.ImportRequested{
			ImportID: id, URL: body.URL, OwnerID: ownerID, OwnerName: ownerName, Title: body.Title,
		})
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not register import")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id, "status": StatusQueued, "statusUrl": "/imports/" + id})
}

// GET /imports?ownerId=1 → últimas 50 importações (do usuário, se informado).
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	query := `SELECT ` + importColumns + ` FROM imports`
	var args []any
	if owner := r.URL.Query().Get("ownerId"); owner != "" {
		query += ` WHERE owner_id = $1`
		args = append(args, owner)
	}
	rows, err := a.db.Query(r.Context(), query+` ORDER BY created_at DESC LIMIT 50`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	list := []Import{}
	for rows.Next() {
		i, err := scanImport(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list = append(list, i)
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	i, err := getImport(r.Context(), a.db, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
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
