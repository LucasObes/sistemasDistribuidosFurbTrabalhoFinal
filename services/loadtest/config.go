package main

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Endpoint, Region, Cluster, Network, Socket, Target, Queue, Listen string
}

func loadConfig() (Config, error) {
	env := func(name, fallback string) string {
		if value := os.Getenv(name); value != "" {
			return value
		}

		return fallback
	}

	c := Config{
		Endpoint: env("AWS_ENDPOINT_URL", "http://ministack:4566"),
		Region:   env("AWS_REGION", "us-east-1"), Cluster: env("ECS_CLUSTER", "streamhub"),
		Network: env("DOCKER_NETWORK", "streamhub-ministack"), Socket: env("DOCKER_SOCKET", "/var/run/docker.sock"),
		Target: strings.TrimRight(env("VIDEO_API_URL", "http://host.docker.internal:18081"), "/"),
		Queue:  env("SCANNER_QUEUE", "scanner-scan-requested"), Listen: env("LISTEN_ADDR", ":8085"),
	}

	if c.Endpoint != "http://ministack:4566" || c.Target != "http://host.docker.internal:18081" {
		return c, fmt.Errorf("load testing is restricted to the local MiniStack environment")
	}

	return c, nil
}
