package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Local guarda os objetos em <root>/<bucket>/<key> e imita as presigned URLs
// do S3 com uma assinatura HMAC + expiração.
type Local struct {
	root      string
	publicURL string
	key       []byte
}

func NewLocal(root, publicURL, signingKey string) *Local {
	return &Local{root: root, publicURL: strings.TrimRight(publicURL, "/"), key: []byte(signingKey)}
}

func (l *Local) path(bucket, key string) (string, error) {
	if bucket == "" || key == "" || strings.ContainsAny(bucket+key, `/\`) || strings.Contains(bucket+key, "..") {
		return "", fmt.Errorf("invalid object name %q/%q", bucket, key)
	}

	return filepath.Join(l.root, bucket, key), nil
}

func (l *Local) Put(_ context.Context, bucket, key string, body io.ReadSeeker, _ int64, _ string) error {
	p, err := l.path(bucket, key)

	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	tmp := p + ".part"
	f, err := os.Create(tmp)

	if err != nil {
		return err
	}

	if _, err := io.Copy(f, body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(tmp, p)
}

func (l *Local) Open(_ context.Context, bucket, key string) (io.ReadCloser, error) {
	p, err := l.path(bucket, key)

	if err != nil {
		return nil, err
	}

	f, err := os.Open(p)

	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}

	return f, err
}

func (l *Local) Move(_ context.Context, srcBucket, srcKey, dstBucket, dstKey string) error {
	src, err := l.path(srcBucket, srcKey)

	if err != nil {
		return err
	}

	dst, err := l.path(dstBucket, dstKey)

	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	return os.Rename(src, dst)
}

func (l *Local) Delete(_ context.Context, bucket, key string) error {
	p, err := l.path(bucket, key)

	if err != nil {
		return err
	}

	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

func (l *Local) SignedURL(_ context.Context, bucket, key string, ttl time.Duration) (string, error) {
	exp := time.Now().Add(ttl).Unix()
	return fmt.Sprintf("%s/media/%s/%s?exp=%d&sig=%s",
		l.publicURL, url.PathEscape(bucket), url.PathEscape(key), exp, l.sign(bucket, key, exp)), nil
}

func (l *Local) sign(bucket, key string, exp int64) string {
	mac := hmac.New(sha256.New, l.key)
	fmt.Fprintf(mac, "%s/%s:%d", bucket, key, exp)
	return hex.EncodeToString(mac.Sum(nil))
}

// MediaHandler serve GET /media/{bucket}/{key}?exp=..&sig=.. com suporte a
// Range (necessário para o player conseguir avançar o vídeo).
func (l *Local) MediaHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bucket, key := r.PathValue("bucket"), r.PathValue("key")
		exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
		sig := r.URL.Query().Get("sig")

		if exp < time.Now().Unix() || !hmac.Equal([]byte(sig), []byte(l.sign(bucket, key, exp))) {
			http.Error(w, "invalid or expired signature", http.StatusForbidden)
			return
		}

		p, err := l.path(bucket, key)

		if err != nil {
			http.NotFound(w, r)
			return
		}

		http.ServeFile(w, r, p)
	})
}

var (
	_ Storage     = (*Local)(nil)
	_ MediaServer = (*Local)(nil)
)
