package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	PhaseSending  = "enviando"
	PhaseDraining = "processando"
	PhaseComplete = "concluído"
	PhasePending  = "concluído com pendências"
	MaxRequests   = 1500
)

type Profile struct {
	StartRate    int `json:"startRate"`
	MaxRate      int `json:"maxRate"`
	Step         int `json:"step"`
	StageSeconds int `json:"stageSeconds"`
	Concurrency  int `json:"concurrency"`
}

func (p Profile) rates() ([]int, error) {
	if p.StartRate < 1 || p.MaxRate < p.StartRate || p.MaxRate > 20 || p.Step < 1 || p.Step > 20 || p.StageSeconds < 5 || p.StageSeconds > 120 || p.Concurrency < 1 || p.Concurrency > 64 {
		return nil, fmt.Errorf("use 1 a 20 req/s, etapas de 5 a 120 s e concorrência de 1 a 64")
	}

	var rates []int
	total := 0

	for rate := p.StartRate; rate <= p.MaxRate; rate += p.Step {
		rates = append(rates, rate)
		total += rate * p.StageSeconds
	}

	if total > MaxRequests || len(rates)*p.StageSeconds > 600 {
		return nil, fmt.Errorf("o perfil deve ter no máximo %d uploads e 600 s de envio", MaxRequests)
	}

	return rates, nil
}

type Run struct {
	ID             string      `json:"id"`
	Phase          string      `json:"phase"`
	Profile        Profile     `json:"profile"`
	Started        time.Time   `json:"started"`
	Finished       *time.Time  `json:"finished,omitempty"`
	TargetRate     int         `json:"targetRate"`
	Scheduled      int         `json:"scheduled"`
	Sent           int         `json:"sent"`
	Accepted       int         `json:"accepted"`
	Failed         int         `json:"failed"`
	Skipped        int         `json:"skipped"`
	InFlight       int         `json:"inFlight"`
	Processed      int         `json:"processed"`
	BusinessFailed int         `json:"businessFailed"`
	Pending        int         `json:"pending"`
	HTTPP95        float64     `json:"httpP95"`
	PipelineP95    float64     `json:"pipelineP95"`
	LastError      string      `json:"lastError"`
	StatusCodes    map[int]int `json:"statusCodes"`
}

type job struct {
	ID      string
	Started time.Time
}

type Runner struct {
	mu        sync.Mutex
	client    *http.Client
	target    string
	root      context.Context
	run       *Run
	cancel    context.CancelFunc
	jobs      map[string]job
	latencies []float64
	pipeline  []float64
}

func NewRunner(ctx context.Context, client *http.Client, target string) *Runner {
	return &Runner{root: ctx, client: client, target: target}
}

func (r *Runner) Snapshot() *Run {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.run == nil {
		return nil
	}

	snapshot := *r.run
	snapshot.Pending = len(r.jobs)
	snapshot.HTTPP95 = percentile(r.latencies)
	snapshot.PipelineP95 = percentile(r.pipeline)
	snapshot.StatusCodes = make(map[int]int, len(r.run.StatusCodes))

	for code, count := range r.run.StatusCodes {
		snapshot.StatusCodes[code] = count
	}

	return &snapshot
}

func percentile(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	return copyValues[int(math.Ceil(float64(len(copyValues))*.95))-1]
}

func (r *Runner) Start(profile Profile) error {
	rates, err := profile.rates()

	if err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.run != nil && (r.run.Phase == PhaseSending || r.run.Phase == PhaseDraining || len(r.jobs) > 0) {
		return fmt.Errorf("já existe um teste em execução")
	}

	ctx, cancel := context.WithCancel(r.root)
	r.cancel = cancel
	r.run = &Run{ID: strconv.FormatInt(time.Now().UnixMilli(), 10), Phase: PhaseSending, Profile: profile, Started: time.Now(), StatusCodes: make(map[int]int)}

	r.jobs = make(map[string]job)
	r.latencies, r.pipeline = nil, nil
	go r.execute(ctx, profile, rates)
	return nil
}

func (r *Runner) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Runner) execute(scheduleCtx context.Context, profile Profile, rates []int) {
	pollStop, pollDone := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(pollDone)
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-pollStop:
				return
			case <-r.root.Done():
				return
			case <-ticker.C:
				r.pollJobs()
			}
		}
	}()

	slots := make(chan struct{}, profile.Concurrency)
	var workers sync.WaitGroup
	sequence := 0
outer:
	for _, rate := range rates {
		r.mu.Lock()
		r.run.TargetRate = rate
		r.mu.Unlock()
		ticker := time.NewTicker(time.Second / time.Duration(rate))

		for i := 0; i < rate*profile.StageSeconds; i++ {
			select {
			case <-scheduleCtx.Done():
				ticker.Stop()
				break outer
			case <-ticker.C:
			}

			r.mu.Lock()
			r.run.Scheduled++
			r.mu.Unlock()

			select {
			case slots <- struct{}{}:
				sequence++
				workers.Add(1)
				go func(n int) { defer workers.Done(); defer func() { <-slots }(); r.upload(n) }(sequence)

			default:
				r.mu.Lock()
				r.run.Skipped++
				r.mu.Unlock()
			}
		}

		ticker.Stop()
	}

	workers.Wait()
	close(pollStop)
	<-pollDone
	r.mu.Lock()
	r.run.TargetRate = 0
	r.run.Phase = PhaseDraining
	r.mu.Unlock()
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	for {
		r.pollJobs()
		r.mu.Lock()
		pending := len(r.jobs)
		r.mu.Unlock()

		if pending == 0 {
			r.finish(PhaseComplete)
			return
		}

		select {
		case <-r.root.Done():
			r.finish(PhasePending)
			return
		case <-deadline.C:
			r.finish(PhasePending)
			return
		case <-ticker.C:
		}
	}
}

func (r *Runner) finish(phase string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	r.run.Finished = &now
	r.run.Phase = phase
}

func (r *Runner) upload(sequence int) {
	r.mu.Lock()
	id := r.run.ID
	r.run.Sent++
	r.run.InFlight++
	r.mu.Unlock()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("title", "loadtest-"+id+"-"+strconv.Itoa(sequence))
	part, _ := writer.CreateFormFile("file", "loadtest.mp4")
	_, _ = part.Write(make([]byte, 2048))
	_ = writer.Close()
	ctx, cancel := context.WithTimeout(r.root, 15*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, r.target+"/videos", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-User-Id", id+fmt.Sprintf("%04d", sequence))
	request.Header.Set("X-User-Name", "loadtest-"+id)
	request.Header.Set("Idempotency-Key", "loadtest-"+id+"-"+strconv.Itoa(sequence))
	started := time.Now()
	response, err := r.client.Do(request)
	code := 0
	var accepted struct {
		ID string `json:"id"`
	}

	if err == nil {
		code = response.StatusCode

		if code == http.StatusAccepted {
			err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&accepted)
		} else {
			err = fmt.Errorf("upload HTTP %d", code)
		}

		response.Body.Close()
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.run.InFlight--
	r.latencies = append(r.latencies, float64(time.Since(started).Microseconds())/1000)
	r.run.StatusCodes[code]++

	if err != nil || accepted.ID == "" {
		r.run.Failed++
		r.run.LastError = fmt.Sprintf("upload: %v (HTTP %d)", err, code)
		return
	}

	r.run.Accepted++
	r.jobs[accepted.ID] = job{accepted.ID, started}
}

func (r *Runner) pollJobs() {
	r.mu.Lock()
	jobs := make([]job, 0, len(r.jobs))

	for _, j := range r.jobs {
		jobs = append(jobs, j)
	}

	r.mu.Unlock()
	slots := make(chan struct{}, 8)
	var workers sync.WaitGroup

	for _, j := range jobs {
		if r.root.Err() != nil {
			break
		}

		slots <- struct{}{}

		workers.Add(1)
		go func(j job) { defer workers.Done(); defer func() { <-slots }(); r.pollJob(j) }(j)
	}

	workers.Wait()
}

func (r *Runner) pollJob(j job) {
	ctx, cancel := context.WithTimeout(r.root, 10*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.target+"/videos/"+j.ID, nil)
	response, err := r.client.Do(request)

	if err != nil {
		r.jobError(err)
		return
	}

	var body struct {
		Video struct {
			Status string `json:"status"`
		} `json:"video"`
	}

	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body)
	response.Body.Close()

	if err != nil || response.StatusCode != http.StatusOK {
		r.jobError(fmt.Errorf("status HTTP %d: %v", response.StatusCode, err))
		return
	}

	status := body.Video.Status
	clean := status == "IN_REVIEW"

	if clean {
		// Reprova somente IDs retornados ao gerador: remove objetos e libera cota por compensação.
		request, _ = http.NewRequestWithContext(ctx, http.MethodPost, r.target+"/videos/"+j.ID+"/review", strings.NewReader(`{"approved":false,"reason":"Limpeza do teste de carga","reviewer":"loadtest"}`))
		request.Header.Set("Content-Type", "application/json")
		response, err = r.client.Do(request)

		if err != nil {
			r.jobError(err)
			return
		}

		response.Body.Close()

		if response.StatusCode != http.StatusOK {
			r.jobError(fmt.Errorf("cleanup HTTP %d", response.StatusCode))
			return
		}
	}

	if clean || status == "PUBLISHED" || strings.HasPrefix(status, "REJECTED") {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.jobs, j.ID)

		if clean {
			r.run.Processed++
			r.pipeline = append(r.pipeline, float64(time.Since(j.Started).Milliseconds()))
		} else {
			r.run.BusinessFailed++
		}
	}
}

func (r *Runner) jobError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.run.LastError = err.Error()
}
