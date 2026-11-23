package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func testRunner(server *httptest.Server) *Runner {
	r := NewRunner(context.Background(), server.Client(), server.URL)
	r.run = &Run{ID: "1740000000000", Phase: PhaseSending, StatusCodes: make(map[int]int)}

	r.jobs = make(map[string]job)
	return r
}

func TestProfileBoundsAndRamp(t *testing.T) {
	p := Profile{StartRate: 1, MaxRate: 4, Step: 1, StageSeconds: 10, Concurrency: 4}

	rates, err := p.rates()

	if err != nil || len(rates) != 4 || rates[3] != 4 {
		t.Fatalf("rates=%v err=%v", rates, err)
	}

	p.MaxRate = 20
	p.StageSeconds = 120

	if _, err = p.rates(); err == nil {
		t.Fatal("unbounded profile accepted")
	}

	p.Step = int(^uint(0) >> 1)

	if _, err = p.rates(); err == nil {
		t.Fatal("overflowing increment accepted")
	}
}

func TestUploadsUseDistinctUsersAndTrackOnlyAcceptedIDs(t *testing.T) {
	users := make(map[string]bool)
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if err := req.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}

		if req.Header.Get("Idempotency-Key") == "" || req.FormValue("title") == "" {
			t.Error("missing test identity")
		}

		if _, err := strconv.ParseInt(req.Header.Get("X-User-Id"), 10, 64); err != nil {
			t.Error(err)
		}

		mu.Lock()
		users[req.Header.Get("X-User-Id")] = true
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": req.Header.Get("Idempotency-Key")})
	}))

	defer server.Close()
	runner := testRunner(server)
	runner.upload(1)
	runner.upload(2)
	result := runner.Snapshot()

	if result.Accepted != 2 || result.Pending != 2 || len(users) != 2 || result.InFlight != 0 {
		t.Fatalf("snapshot=%+v users=%v", result, users)
	}
}

func TestHTTPFailureDoesNotBecomeProcessingJob(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))

	defer server.Close()
	runner := testRunner(server)
	runner.upload(1)
	result := runner.Snapshot()

	if result.Failed != 1 || result.Pending != 0 || result.StatusCodes[503] != 1 {
		t.Fatalf("%+v", result)
	}
}

func TestCleanupOnlyReviewsAcceptedVideo(t *testing.T) {
	reviewed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /videos/owned":
			_, _ = w.Write([]byte(`{"video":{"status":"IN_REVIEW"}}`))
		case "POST /videos/owned/review":
			var body struct {
				Approved bool
				Reason   string
			}

			_ = json.NewDecoder(r.Body).Decode(&body)

			if body.Approved || !strings.Contains(body.Reason, "carga") {
				t.Error("incorrect cleanup")
			}

			reviewed = true
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))

	defer server.Close()
	runner := testRunner(server)
	j := job{"owned", time.Now().Add(-time.Second)}

	runner.jobs[j.ID] = j
	runner.pollJobs()
	result := runner.Snapshot()

	if !reviewed || result.Processed != 1 || result.Pending != 0 || result.PipelineP95 < 1000 {
		t.Fatalf("%+v", result)
	}
}

func TestStopBeforeDispatchDoesNotEmitUploads(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner := NewRunner(ctx, &http.Client{}, "http://127.0.0.1:1")
	profile := Profile{StartRate: 1, MaxRate: 1, Step: 1, StageSeconds: 5, Concurrency: 1}

	if err := runner.Start(profile); err != nil {
		t.Fatal(err)
	}

	runner.Stop()
	deadline := time.Now().Add(2 * time.Second)

	for time.Now().Before(deadline) {
		result := runner.Snapshot()

		if result.Phase == PhaseComplete {
			if result.Sent != 0 {
				t.Fatal("uploads emitted after immediate cancellation")
			}

			return
		}

		time.Sleep(time.Millisecond * 10)
	}

	t.Fatal("run did not finish")
}

func TestCPUFormulaHandlesCounterReset(t *testing.T) {
	var stats dockerStats
	stats.CPU.Online = 2
	stats.CPU.System = 2000
	stats.Previous.System = 1000
	stats.CPU.Usage.Total = 200
	stats.Previous.Usage.Total = 100

	if stats.cpuPercent() != 20 {
		t.Fatalf("CPU=%v", stats.cpuPercent())
	}

	stats.Previous.Usage.Total = 300

	if stats.cpuPercent() != 0 {
		t.Fatal("counter reset must not underflow")
	}
}
