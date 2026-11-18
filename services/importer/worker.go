package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
)

// Depois de tantas tentativas com erro transitório (ex.: video-service fora), desiste.
const maxAttempts = 3

type Worker struct {
	db          *pgxpool.Pool
	videoAPI    string
	maxFilesize string
	timeout     time.Duration
}

// permanentError: não adianta tentar de novo (vídeo privado, link inválido, 4xx...).
type permanentError struct{ msg string }

func (e permanentError) Error() string { return e.msg }

// Handle consome ImportRequested. Erro de volta = mensagem reentregue (at-least-once);
// o status da importação é a guarda contra duplicata, e o Idempotency-Key no upload
// garante que uma reentrega depois do upload não cria um segundo vídeo.
func (w *Worker) Handle(ctx context.Context, env messaging.Envelope) error {
	var req contracts.ImportRequested
	if err := env.Decode(&req); err != nil {
		return err
	}
	log := slog.With("importId", req.ImportID, "correlationId", env.CorrelationID)

	var attempts int
	err := w.db.QueryRow(ctx, `UPDATE imports SET status = $2, attempts = attempts + 1, progress = 0, error = NULL, updated_at = now()
	                           WHERE id = $1 AND status NOT IN ($3, $4) RETURNING attempts`,
		req.ImportID, StatusDownloading, StatusDone, StatusFailed).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Info("import already finished or unknown, duplicate ignored")
		return nil
	}
	if err != nil {
		return err
	}
	log.Info("import started", "url", req.URL, "attempt", attempts)

	jobCtx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	videoID, err := w.run(jobCtx, req, dir)
	switch {
	case err == nil:
		_, err = w.db.Exec(ctx, `UPDATE imports SET status = $2, video_id = $3, progress = 100, updated_at = now() WHERE id = $1`,
			req.ImportID, StatusDone, videoID)
		log.Info("import done", "videoId", videoID)
		return err
	case ctx.Err() != nil:
		return ctx.Err() // serviço desligando: sem ack, outra réplica retoma
	case errors.As(err, new(permanentError)), errors.Is(jobCtx.Err(), context.DeadlineExceeded), attempts >= maxAttempts:
		log.Warn("import failed", "err", err)
		_, dbErr := w.db.Exec(ctx, `UPDATE imports SET status = $2, error = $3, updated_at = now() WHERE id = $1`,
			req.ImportID, StatusFailed, truncate(err.Error(), 500))
		return dbErr
	default:
		return err // transitório: reentrega
	}
}

func (w *Worker) run(ctx context.Context, req contracts.ImportRequested, dir string) (string, error) {
	file, ytTitle, err := w.download(ctx, req.ImportID, req.URL, dir)
	if err != nil {
		return "", err
	}
	title := req.Title
	if title == "" {
		title = ytTitle
	}
	if title == "" {
		title = filepath.Base(file)
	}
	if _, err := w.db.Exec(ctx, `UPDATE imports SET status = $2, progress = 100, title = COALESCE(title, $3), updated_at = now() WHERE id = $1`,
		req.ImportID, StatusUploading, title); err != nil {
		return "", err
	}
	return w.upload(ctx, req, title, file)
}

var percentRe = regexp.MustCompile(`([\d.]+)%`)

// download roda o yt-dlp: "bv*+ba/b" = melhor vídeo + melhor áudio (sem limite de
// resolução), juntados pelo ffmpeg num .mp4. Devolve o caminho do arquivo e o título.
func (w *Worker) download(ctx context.Context, importID, url, dir string) (file, title string, err error) {
	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-f", "bv*+ba/b", "--merge-output-format", "mp4",
		"--no-playlist", "--max-filesize", w.maxFilesize,
		"-o", filepath.Join(dir, "%(id)s.%(ext)s"),
		"--no-simulate", "--newline", "--progress",
		"--progress-template", "download:PROGRESS %(progress._percent_str)s",
		"--print", "after_move:TITLE %(title)s",
		"--print", "after_move:FILE %(filepath)s",
		"--", url)
	out, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return "", "", fmt.Errorf("yt-dlp não iniciou: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); pw.Close() }()

	var lastMsg string
	lastUpdate := time.Now()
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "PROGRESS "):
			if m := percentRe.FindStringSubmatch(line); m != nil && time.Since(lastUpdate) > 2*time.Second {
				pct, _ := strconv.ParseFloat(m[1], 32)
				_, _ = w.db.Exec(ctx, `UPDATE imports SET progress = $2, updated_at = now() WHERE id = $1`, importID, pct)
				lastUpdate = time.Now()
			}
		case strings.HasPrefix(line, "TITLE "):
			title = strings.TrimPrefix(line, "TITLE ")
		case strings.HasPrefix(line, "FILE "):
			file = strings.TrimPrefix(line, "FILE ")
		case line != "":
			lastMsg = line
			if strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "WARNING") {
				slog.Info("yt-dlp", "importId", importID, "msg", line)
			}
		}
	}
	if err := <-done; err != nil {
		if ctx.Err() != nil {
			return "", "", fmt.Errorf("download cancelado: %w", ctx.Err())
		}
		return "", "", permanentError{"yt-dlp: " + lastMsg}
	}
	if file == "" {
		// ex.: vídeo maior que IMPORT_MAX_FILESIZE (o yt-dlp pula sem erro)
		return "", "", permanentError{"nenhum arquivo baixado: " + lastMsg}
	}
	return file, title, nil
}

// upload envia o arquivo para o video-service como se fosse o usuário, em streaming
// (o arquivo pode ter GBs). Idempotency-Key = id da importação.
func (w *Worker) upload(ctx context.Context, req contracts.ImportRequested, title, file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()

	contentType := mime.TypeByExtension(filepath.Ext(file))
	if contentType == "" {
		contentType = "video/mp4"
	}
	body, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		pw.CloseWithError(func() error {
			if err := mw.WriteField("title", title); err != nil {
				return err
			}
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(file)))
			h.Set("Content-Type", contentType)
			part, err := mw.CreatePart(h)
			if err != nil {
				return err
			}
			if _, err := io.Copy(part, f); err != nil {
				return err
			}
			return mw.Close()
		}())
	}()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, w.videoAPI+"/videos", body)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("X-User-Id", strconv.FormatInt(req.OwnerID, 10))
	httpReq.Header.Set("X-User-Name", req.OwnerName)
	httpReq.Header.Set("Idempotency-Key", req.ImportID)

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("video-service indisponível: %w", err)
	}
	defer resp.Body.Close()
	var res struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&res)
	switch {
	case resp.StatusCode == http.StatusAccepted && res.ID != "":
		return res.ID, nil
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return "", permanentError{fmt.Sprintf("video-service recusou (%d): %s", resp.StatusCode, res.Error)}
	default:
		return "", fmt.Errorf("video-service respondeu %d: %s", resp.StatusCode, res.Error)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
