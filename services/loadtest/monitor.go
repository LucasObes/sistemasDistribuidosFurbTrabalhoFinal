package main

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

var serviceNames = []string{"web", "video", "quota", "notification", "importer", "scanner"}

type ServiceMetric struct {
	Name    string `json:"name"`
	Desired int32  `json:"desired"`
	Running int32  `json:"running"`
	Pending int32  `json:"pending"`
}

type QueueMetric struct {
	Waiting  int `json:"waiting"`
	InFlight int `json:"inFlight"`
	DLQ      int `json:"dlq"`
}

type ResourceMetric struct {
	CPU    float64 `json:"cpu"`
	Memory uint64  `json:"memory"`
	Tasks  int     `json:"tasks"`
}

type Sample struct {
	Time         time.Time                 `json:"time"`
	Queue        QueueMetric               `json:"queue"`
	QueueValid   bool                      `json:"queueValid"`
	Services     []ServiceMetric           `json:"services"`
	Resources    map[string]ResourceMetric `json:"resources"`
	TargetRate   int                       `json:"targetRate"`
	ActualRate   float64                   `json:"actualRate"`
	AcceptedRate float64                   `json:"acceptedRate"`
	HTTPP95      float64                   `json:"httpP95"`
}

type Event struct {
	Time    time.Time `json:"time"`
	Message string    `json:"message"`
}

type Dashboard struct {
	Sample     Sample            `json:"sample"`
	Containers []ContainerMetric `json:"containers"`
	History    []Sample          `json:"history"`
	Events     []Event           `json:"events"`
	Run        *Run              `json:"run"`
	Errors     []string          `json:"errors"`
	Target     string            `json:"target"`
}

type ECSReader interface {
	DescribeServices(context.Context, *ecs.DescribeServicesInput, ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error)
}

type QueueReader interface {
	GetQueueUrl(context.Context, *sqs.GetQueueUrlInput, ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error)
	GetQueueAttributes(context.Context, *sqs.GetQueueAttributesInput, ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error)
}

type ContainerReader interface {
	Containers(context.Context) ([]ContainerMetric, error)
}

type Monitor struct {
	mu                     sync.Mutex
	ecs                    ECSReader
	queues                 QueueReader
	docker                 ContainerReader
	runner                 *Runner
	config                 Config
	state                  Dashboard
	lastSent, lastAccepted int
	lastRun                string
	lastSample             time.Time
}

func NewMonitor(c Config, e ECSReader, q QueueReader, d ContainerReader, r *Runner) *Monitor {
	return &Monitor{config: c, ecs: e, queues: q, docker: d, runner: r, state: Dashboard{Target: c.Target, History: []Sample{}, Events: []Event{}, Errors: []string{}}}
}

func (m *Monitor) Snapshot() Dashboard {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := m.state
	result.Run = m.runner.Snapshot()
	return result
}

func (m *Monitor) Watch(ctx context.Context) {
	for ctx.Err() == nil {
		m.collect(ctx)

		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (m *Monitor) queue(ctx context.Context, name string) (int, int, error) {
	resolved, err := m.queues.GetQueueUrl(ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(name)})

	if err != nil {
		return 0, 0, err
	}

	result, err := m.queues.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{QueueUrl: resolved.QueueUrl, AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameApproximateNumberOfMessages, sqstypes.QueueAttributeNameApproximateNumberOfMessagesNotVisible}})

	if err != nil {
		return 0, 0, err
	}

	waiting, err := strconv.Atoi(result.Attributes["ApproximateNumberOfMessages"])

	if err != nil {
		return 0, 0, err
	}

	active, err := strconv.Atoi(result.Attributes["ApproximateNumberOfMessagesNotVisible"])
	return waiting, active, err
}

func (m *Monitor) collect(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	now := time.Now()
	sample := Sample{Time: now, Resources: make(map[string]ResourceMetric)}

	var messages []string
	result, err := m.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: aws.String(m.config.Cluster), Services: serviceNames})

	if err != nil {
		messages = append(messages, "ECS: "+err.Error())
	} else {
		for _, s := range result.Services {
			sample.Services = append(sample.Services, ServiceMetric{aws.ToString(s.ServiceName), s.DesiredCount, s.RunningCount, s.PendingCount})
		}

		if len(result.Services) != len(serviceNames) {
			messages = append(messages, "ECS: provisionamento incompleto")
		}
	}

	waiting, active, err := m.queue(ctx, m.config.Queue)

	if err != nil {
		messages = append(messages, "SQS: "+err.Error())
	} else {
		sample.Queue.Waiting, sample.Queue.InFlight, sample.QueueValid = waiting, active, true
	}

	dead, _, err := m.queue(ctx, m.config.Queue+"-dlq")

	if err != nil {
		messages = append(messages, "DLQ: "+err.Error())
	} else {
		sample.Queue.DLQ = dead
	}

	containers, err := m.docker.Containers(ctx)

	if err != nil {
		messages = append(messages, "Docker: "+err.Error())
	}

	for _, c := range containers {
		if c.Error != "" {
			messages = append(messages, c.Name+": "+c.Error)
			continue
		}

		resource := sample.Resources[c.Service]
		resource.CPU += c.CPU
		resource.Memory += c.Memory
		resource.Tasks++
		sample.Resources[c.Service] = resource
	}

	run := m.runner.Snapshot()
	m.mu.Lock()
	defer m.mu.Unlock()

	if run != nil {
		if m.lastRun != run.ID {
			m.lastSent, m.lastAccepted = 0, 0
			m.lastRun = run.ID
			m.state.History = nil
			m.state.Events = nil
			m.state.Events = append(m.state.Events, Event{now, "Iniciado teste " + run.ID})
		}

		elapsed := now.Sub(m.lastSample).Seconds()

		if elapsed > 0 && !m.lastSample.IsZero() {
			sample.ActualRate = float64(run.Sent-m.lastSent) / elapsed
			sample.AcceptedRate = float64(run.Accepted-m.lastAccepted) / elapsed
		}

		sample.TargetRate, sample.HTTPP95 = run.TargetRate, run.HTTPP95
		m.lastSent, m.lastAccepted = run.Sent, run.Accepted
	}

	for _, s := range sample.Services {
		for _, previous := range m.state.Sample.Services {
			if s.Name == previous.Name && (s.Desired != previous.Desired || s.Running != previous.Running) {
				m.state.Events = append(m.state.Events, Event{now, fmt.Sprintf("%s: desejadas %d, executando %d, pendentes %d", s.Name, s.Desired, s.Running, s.Pending)})
			}
		}
	}

	m.lastSample = now
	m.state.Sample, m.state.Containers, m.state.Errors = sample, containers, messages
	m.state.History = append(append([]Sample(nil), m.state.History...), sample)

	if len(m.state.History) > 600 {
		m.state.History = m.state.History[len(m.state.History)-600:]
	}

	if len(m.state.Events) > 100 {
		m.state.Events = append([]Event(nil), m.state.Events[len(m.state.Events)-100:]...)
	}
}
