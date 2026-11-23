package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"streamhub/libs/contracts"
	"streamhub/libs/messaging"
	"streamhub/scanner/engine"
)

type readerProbe struct{}

func (readerProbe) Open(context.Context, string, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("video")), nil
}

type engineProbe struct {
	infected bool
	err      error
}

func (e engineProbe) Name() string { return "test" }

func (e engineProbe) Scan(context.Context, io.Reader) (engine.Verdict, error) {
	return engine.Verdict{Infected: e.infected}, e.err
}

type publisherProbe struct {
	envelope messaging.Envelope
	err      error
}

func (p *publisherProbe) Publish(_ context.Context, envelope messaging.Envelope) error {
	p.envelope = envelope
	return p.err
}

func TestWorkerVerdictsAndPublishFailure(t *testing.T) {
	for _, test := range []struct {
		name         string
		engine       engineProbe
		publishError error
		result       string
	}{
		{"clean", engineProbe{}, nil, contracts.ScanClean},
		{"infected", engineProbe{infected: true}, nil, contracts.ScanInfected},
		{"fail closed", engineProbe{err: errors.New("offline")}, nil, contracts.ScanError},
		{"broker offline", engineProbe{}, errors.New("offline"), contracts.ScanClean},
	} {
		t.Run(test.name, func(t *testing.T) {
			publisher := &publisherProbe{err: test.publishError}

			worker := NewWorker(readerProbe{}, test.engine, publisher, slog.New(slog.NewTextHandler(io.Discard, nil)), "scanner-1")
			request, _ := messaging.NewEnvelope(contracts.TypeScanRequested, "correlation", contracts.ScanRequested{VideoID: "video", Bucket: "staging", Key: "key"})

			err := worker.Handle(context.Background(), request)

			if !errors.Is(err, test.publishError) {
				t.Fatalf("handler error: %v", err)
			}

			var result contracts.VideoScanned

			if err := publisher.envelope.Decode(&result); err != nil {
				t.Fatal(err)
			}

			if result.Result != test.result || publisher.envelope.CorrelationID != "correlation" {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}
