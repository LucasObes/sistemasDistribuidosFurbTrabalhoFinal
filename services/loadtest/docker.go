package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type ContainerMetric struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Service     string  `json:"service"`
	CPU         float64 `json:"cpu"`
	Memory      uint64  `json:"memory"`
	MemoryLimit uint64  `json:"memoryLimit"`
	NetworkRX   uint64  `json:"networkRX"`
	NetworkTX   uint64  `json:"networkTX"`
	Error       string  `json:"error,omitempty"`
}

type DockerMonitor struct {
	client  *http.Client
	network string
}

func NewDockerMonitor(socket, network string) *DockerMonitor {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}

	return &DockerMonitor{client: &http.Client{Transport: transport, Timeout: 5 * time.Second}, network: network}
}

func (d *DockerMonitor) get(ctx context.Context, path string, target any) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil)
	response, err := d.client.Do(req)

	if err != nil {
		return err
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Docker API HTTP %d", response.StatusCode)
	}

	return json.NewDecoder(response.Body).Decode(target)
}

type dockerStats struct {
	CPU struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`

		System uint64 `json:"system_cpu_usage"`
		Online int    `json:"online_cpus"`
	} `json:"cpu_stats"`

	Previous struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`

		System uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`

	Memory struct {
		Usage, Limit uint64
		Stats        map[string]uint64
	} `json:"memory_stats"`

	Networks map[string]struct {
		RX uint64 `json:"rx_bytes"`
		TX uint64 `json:"tx_bytes"`
	} `json:"networks"`
}

func (s dockerStats) cpuPercent() float64 {
	if s.CPU.Usage.Total < s.Previous.Usage.Total || s.CPU.System <= s.Previous.System || s.Previous.System == 0 {
		return 0
	}

	cpus := s.CPU.Online

	if cpus < 1 {
		cpus = 1
	}

	return float64(s.CPU.Usage.Total-s.Previous.Usage.Total) / float64(s.CPU.System-s.Previous.System) * float64(cpus) * 100
}

func (d *DockerMonitor) Containers(ctx context.Context) ([]ContainerMetric, error) {
	filters, _ := json.Marshal(map[string][]string{"network": {d.network}})

	var containers []struct {
		ID     string
		Names  []string
		Labels map[string]string
	}

	if err := d.get(ctx, "/containers/json?filters="+url.QueryEscape(string(filters)), &containers); err != nil {
		return nil, err
	}

	results := make([]ContainerMetric, len(containers))
	var workers sync.WaitGroup

	for i := range containers {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			c := containers[i]
			metric := ContainerMetric{ID: c.ID[:12], Name: strings.TrimPrefix(c.Names[0], "/"), Service: c.Labels["com.amazonaws.ecs.container-name"]}

			if metric.Service == "" {
				metric.Service = "infra/" + c.Labels["com.docker.compose.service"]

				if c.Labels["ministack"] == "rds" {
					metric.Service = "infra/rds"
				}
			}

			var stats dockerStats

			if err := d.get(ctx, "/containers/"+c.ID+"/stats?stream=false", &stats); err != nil {
				metric.Error = err.Error()
			} else {
				metric.CPU = stats.cpuPercent()
				metric.Memory, metric.MemoryLimit = stats.Memory.Usage, stats.Memory.Limit
				cache := stats.Memory.Stats["inactive_file"]

				if value, ok := stats.Memory.Stats["total_inactive_file"]; ok {
					cache = value
				}

				if cache <= metric.Memory {
					metric.Memory -= cache
				}

				for _, network := range stats.Networks {
					metric.NetworkRX += network.RX
					metric.NetworkTX += network.TX
				}
			}

			results[i] = metric
		}(i)
	}

	workers.Wait()
	sort.Slice(results, func(i, j int) bool { return results[i].Service+results[i].Name < results[j].Service+results[j].Name })

	return results, nil
}
