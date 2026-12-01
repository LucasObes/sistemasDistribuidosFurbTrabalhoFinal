package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type S3Config struct {
	// Endpoint usado pelos serviços (ex.: http://ministack:4566). Vazio = AWS real.
	Endpoint string
	// PublicEndpoint usado nas URLs assinadas que vão para o navegador
	// (ex.: http://localhost:4566). Vazio = igual ao Endpoint.
	PublicEndpoint string
	Region         string
	PathStyle      bool
}

// S3 funciona com qualquer serviço compatível com a API do S3.
// Credenciais vêm da cadeia padrão da AWS (AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY...).
type S3 struct {
	client  *s3.Client
	presign *s3.PresignClient
}

func NewS3(ctx context.Context, c S3Config) (*S3, error) {
	// Sem prazo para a resposta, uma conexão keep-alive para um endpoint que sumiu da rede
	// pendura a chamada (e a transação que a espera). O prazo vale depois do envio do corpo,
	// então uploads grandes não são afetados.
	httpClient := awshttp.NewBuildableClient().WithTransportOptions(func(t *http.Transport) {
		t.ResponseHeaderTimeout = 30 * time.Second
	})

	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(c.Region), config.WithHTTPClient(httpClient))

	if err != nil {
		return nil, err
	}

	newClient := func(endpoint string) *s3.Client {
		return s3.NewFromConfig(cfg, func(o *s3.Options) {
			if endpoint != "" {
				o.BaseEndpoint = aws.String(endpoint)
			}

			o.UsePathStyle = c.PathStyle
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
			o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		})
	}

	public := c.PublicEndpoint

	if public == "" {
		public = c.Endpoint
	}

	return &S3{client: newClient(c.Endpoint), presign: s3.NewPresignClient(newClient(public))}, nil
}

func (s *S3) Put(ctx context.Context, bucket, key string, body io.ReadSeeker, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          body,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
	})

	return err
}

func (s *S3) Open(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})

	var nsk *types.NoSuchKey

	if errors.As(err, &nsk) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	return out.Body, nil
}

func (s *S3) Move(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) error {
	_, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(dstBucket),
		Key:        aws.String(dstKey),
		CopySource: aws.String(srcBucket + "/" + url.PathEscape(srcKey)),
	})

	if err != nil {
		return err
	}

	return s.Delete(ctx, srcBucket, srcKey)
}

func (s *S3) Delete(ctx context.Context, bucket, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})

	return err
}

func (s *S3) SignedURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)},
		s3.WithPresignExpires(ttl))

	if err != nil {
		return "", err
	}

	return req.URL, nil
}

var _ Storage = (*S3)(nil)
