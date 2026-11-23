package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"streamhub/libs/contracts"
)

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type VideoUploader interface {
	Upload(context.Context, contracts.ImportRequested, string, string) (string, error)
}

type HTTPVideoUploader struct {
	client  HTTPDoer
	baseURL string
}

func NewHTTPVideoUploader(client HTTPDoer, baseURL string) *HTTPVideoUploader {
	return &HTTPVideoUploader{client: client, baseURL: baseURL}
}

// upload envia o arquivo para o video-service como se fosse o usuário, em streaming
// (o arquivo pode ter GBs). Idempotency-Key = id da importação.
func (u *HTTPVideoUploader) Upload(ctx context.Context, req contracts.ImportRequested, title, file string) (string, error) {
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
	defer body.Close()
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

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(u.baseURL, "/")+"/videos", body)

	if err != nil {
		return "", err
	}

	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("X-User-Id", strconv.FormatInt(req.OwnerID, 10))
	httpReq.Header.Set("X-User-Name", req.OwnerName)
	httpReq.Header.Set("Idempotency-Key", req.ImportID)

	resp, err := u.client.Do(httpReq)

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
