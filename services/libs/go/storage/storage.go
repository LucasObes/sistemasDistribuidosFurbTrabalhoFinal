// Package storage é a estratégia de armazenamento de objetos (vídeos).
//
// Drivers disponíveis (STORAGE_DRIVER):
//   - local: pastas no disco (volume Docker); URLs assinadas servidas pelo próprio video-service
//   - s3:    qualquer API compatível com S3 (AWS S3, MiniStack, Cloudflare R2, MinIO)
//
// Os "buckets" usados são dois: staging (quarentena, sem acesso público) e
// público (vídeos aprovados).
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var ErrNotFound = errors.New("object not found")

type Storage interface {
	Put(ctx context.Context, bucket, key string, body io.ReadSeeker, size int64, contentType string) error
	Open(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	Move(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) error
	Delete(ctx context.Context, bucket, key string) error
	// SignedURL devolve uma URL temporária que o navegador usa direto (player de vídeo).
	SignedURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

// MediaServer é implementado por drivers que precisam servir os arquivos
// eles mesmos (o driver local). Drivers de nuvem não precisam.
type MediaServer interface {
	MediaHandler() http.Handler
}

func NewFromEnv(ctx context.Context, getenv func(string) string) (Storage, error) {
	driver := getenv("STORAGE_DRIVER")

	if driver == "" {
		driver = "local"
	}

	switch driver {
	case "local":
		return NewLocal(
			envOr(getenv, "LOCAL_STORAGE_DIR", "/data"),
			envOr(getenv, "MEDIA_PUBLIC_URL", "http://localhost:8081"),
			envOr(getenv, "MEDIA_SIGNING_KEY", "dev-signing-key"),
		), nil
	case "s3":
		return NewS3(ctx, S3Config{
			Endpoint:       getenv("S3_ENDPOINT"),
			PublicEndpoint: getenv("S3_PUBLIC_ENDPOINT"),
			Region:         envOr(getenv, "AWS_REGION", "us-east-1"),
			PathStyle:      getenv("S3_FORCE_PATH_STYLE") == "true",
		})

	default:
		return nil, fmt.Errorf("unknown STORAGE_DRIVER %q", driver)
	}
}

func envOr(getenv func(string) string, key, def string) string {
	if v := getenv(key); v != "" {
		return v
	}

	return def
}
