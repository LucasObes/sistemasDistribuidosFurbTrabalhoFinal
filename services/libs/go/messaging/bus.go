// Package messaging define o envelope comum a todas as mensagens e a
// abstração do broker. O código de negócio só conhece a interface Bus;
// a implementação concreta (RabbitMQ ou SNS/SQS) é escolhida
// pela variável de ambiente BROKER_DRIVER.
package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"streamhub/libs/config"
)

// Envelope é o formato obrigatório de toda mensagem (ver contracts/envelope.schema.json).
type Envelope struct {
	MessageID     string          `json:"messageId"`
	CorrelationID string          `json:"correlationId"`
	Type          string          `json:"type"`
	Version       int             `json:"version"`
	OccurredAt    time.Time       `json:"occurredAt"`
	Payload       json.RawMessage `json:"payload"`
}

// NewEnvelope cria um envelope com messageId novo. correlationId deve ser o
// id da saga (no nosso caso, o videoId) para conseguir rastrear o fluxo nos logs.
func NewEnvelope(eventType, correlationID string, payload any) (Envelope, error) {
	body, err := json.Marshal(payload)

	if err != nil {
		return Envelope{}, err
	}

	return Envelope{
		MessageID:     uuid.NewString(),
		CorrelationID: correlationID,
		Type:          eventType,
		Version:       1,
		OccurredAt:    time.Now().UTC(),
		Payload:       body,
	}, nil
}

// Validatable é implementado pelos payloads que validam campos obrigatórios.
type Validatable interface{ Validate() error }

// ErrInvalidPayload indica mensagem venenosa: nunca vai dar certo, então
// depois de N tentativas o broker a manda para a DLQ.
var ErrInvalidPayload = errors.New("invalid payload")

// Decode desserializa o payload e valida os campos obrigatórios.
func (e Envelope) Decode(v any) error {
	if err := json.Unmarshal(e.Payload, v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}

	if val, ok := v.(Validatable); ok {
		if err := val.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
		}
	}

	return nil
}

// Handler processa uma mensagem. Retornar erro faz a mensagem ser reentregue
// (até o limite de tentativas da fila, depois DLQ). Retornar nil confirma (ack).
type Handler func(ctx context.Context, env Envelope) error

// Bus é a estratégia de mensageria.
type Bus interface {
	// Publish publica e só retorna nil depois que o broker confirmou o recebimento.
	Publish(ctx context.Context, env Envelope) error
	// Consume bloqueia consumindo a fila e reconecta sozinho se o broker cair.
	Consume(ctx context.Context, queue string, prefetch int, h Handler)
	Close() error
}

// NewBusFromEnv escolhe a implementação do broker por variável de ambiente.
func NewBusFromEnv(getenv func(string) string) (Bus, error) {
	driver := getenv("BROKER_DRIVER")

	if driver == "" {
		driver = "rabbitmq"
	}

	switch driver {
	case "sqs":
		visibility, err := config.PositiveInt(getenv, "SQS_VISIBILITY_SECONDS", 30)

		if err != nil {
			return nil, err
		}

		retryDelay, err := config.PositiveInt(getenv, "SQS_RETRY_DELAY_SECONDS", 3)

		if err != nil {
			return nil, err
		}

		return NewSQSBus(getenv("AWS_ENDPOINT_URL"), getenv("AWS_REGION"), getenv("SNS_TOPIC_PREFIX"),
			SQSTiming{Visibility: int32(visibility), RetryDelay: int32(retryDelay)})

	case "rabbitmq":
		url := getenv("RABBITMQ_URL")

		if url == "" {
			return nil, errors.New("RABBITMQ_URL is required")
		}

		exchange := getenv("RABBITMQ_EXCHANGE")

		if exchange == "" {
			exchange = "events"
		}

		return NewRabbitBus(url, exchange), nil
	default:
		return nil, fmt.Errorf("unknown BROKER_DRIVER %q", driver)
	}
}
