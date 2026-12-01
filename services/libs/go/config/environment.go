// Package config concentra a leitura validada da configuração de inicialização.
package config

import (
	"fmt"
	"strconv"
)

type Lookup func(string) string

func String(getenv Lookup, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}

	return fallback
}

func PositiveInt(getenv Lookup, key string, fallback int) (int, error) {
	raw := getenv(key)

	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)

	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}

	return value, nil
}
