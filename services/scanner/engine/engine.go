// Package engine é a estratégia de análise de vírus.
//
// SCANNER_DRIVER escolhe o motor:
//   - random: sorteia infectado com probabilidade SCANNER_INFECTED_RATE (padrão)
//   - eicar:  detecta a assinatura de teste EICAR no arquivo (determinístico)
//   - clamav: usa um clamd real via TCP (CLAMAV_ADDR, ex.: clamav:3310)
//
// Qualquer motor é embrulhado pelo Unstable (decorator), que adiciona latência
// e taxa de falha configuráveis (R5): SCANNER_LATENCY_MS, SCANNER_LATENCY_JITTER_MS
// (variação sorteada para mais ou para menos em cada análise) e SCANNER_FAIL_RATE.
package engine

import (
	"context"
	"fmt"
	"io"
	"strconv"
)

type Verdict struct {
	Infected bool
	Detail   string
}

type Engine interface {
	Name() string
	Scan(ctx context.Context, file io.Reader) (Verdict, error)
}

func NewFromEnv(getenv func(string) string) (Engine, error) {
	var inner Engine

	switch driver := envOr(getenv, "SCANNER_DRIVER", "random"); driver {
	case "random":
		inner = &Random{InfectedRate: floatEnv(getenv, "SCANNER_INFECTED_RATE", 0.1)}

	case "eicar":
		inner = &Eicar{}

	case "clamav":
		inner = &ClamAV{Addr: envOr(getenv, "CLAMAV_ADDR", "clamav:3310")}

	default:
		return nil, fmt.Errorf("unknown SCANNER_DRIVER %q", driver)
	}

	latency, _ := strconv.Atoi(envOr(getenv, "SCANNER_LATENCY_MS", "2000"))
	jitter, _ := strconv.Atoi(envOr(getenv, "SCANNER_LATENCY_JITTER_MS", "0"))

	return &Unstable{
		Inner:     inner,
		LatencyMS: latency,
		JitterMS:  jitter,
		FailRate:  floatEnv(getenv, "SCANNER_FAIL_RATE", 0),
	}, nil
}

func envOr(getenv func(string) string, key, def string) string {
	if v := getenv(key); v != "" {
		return v
	}

	return def
}

func floatEnv(getenv func(string) string, key string, def float64) float64 {
	if f, err := strconv.ParseFloat(getenv(key), 64); err == nil {
		return f
	}

	return def
}
