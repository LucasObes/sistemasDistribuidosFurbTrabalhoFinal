package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitBus implementa Bus sobre RabbitMQ.
//
// Reconexão (R6): o publish recria conexão/canal sob demanda quando o broker
// volta, e o Consume roda num laço infinito que reconecta a cada 3s.
// A topologia (exchanges, filas, DLQs) NÃO é declarada aqui: ela vem de
// infra/rabbitmq/definitions.json.
type RabbitBus struct {
	url      string
	exchange string

	mu   sync.Mutex
	conn *amqp.Connection
	ch   *amqp.Channel
}

func NewRabbitBus(url, exchange string) *RabbitBus {
	return &RabbitBus{url: url, exchange: exchange}
}

func (b *RabbitBus) publishChannel() (*amqp.Channel, error) {
	if b.ch != nil && !b.ch.IsClosed() {
		return b.ch, nil
	}

	if b.conn == nil || b.conn.IsClosed() {
		conn, err := amqp.Dial(b.url)

		if err != nil {
			return nil, err
		}

		b.conn = conn
	}

	ch, err := b.conn.Channel()

	if err != nil {
		return nil, err
	}

	if err := ch.Confirm(false); err != nil {
		return nil, err
	}

	b.ch = ch
	return ch, nil
}

func (b *RabbitBus) reset() {
	if b.ch != nil {
		_ = b.ch.Close()
	}

	if b.conn != nil {
		_ = b.conn.Close()
	}

	b.ch, b.conn = nil, nil
}

func (b *RabbitBus) Publish(ctx context.Context, env Envelope) error {
	body, err := json.Marshal(env)

	if err != nil {
		return err
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	ch, err := b.publishChannel()

	if err != nil {
		b.reset()
		return err
	}

	confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, b.exchange, env.Type, false, false, amqp.Publishing{
		ContentType:   "application/json",
		DeliveryMode:  amqp.Persistent,
		MessageId:     env.MessageID,
		CorrelationId: env.CorrelationID,
		Type:          env.Type,
		Timestamp:     env.OccurredAt,
		Body:          body,
	})

	if err != nil {
		b.reset()
		return err
	}

	ok, err := confirm.WaitContext(ctx)

	if err != nil {
		b.reset()
		return err
	}

	if !ok {
		return errors.New("broker did not confirm message")
	}

	return nil
}

func (b *RabbitBus) Consume(ctx context.Context, queue string, prefetch int, h Handler) {
	for ctx.Err() == nil {
		err := b.consumeOnce(ctx, queue, prefetch, h)

		if ctx.Err() != nil {
			return
		}

		slog.Warn("broker connection lost, reconnecting in 3s", "queue", queue, "err", err)

		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (b *RabbitBus) consumeOnce(ctx context.Context, queue string, prefetch int, h Handler) error {
	conn, err := amqp.Dial(b.url)

	if err != nil {
		return err
	}

	defer conn.Close()
	ch, err := conn.Channel()

	if err != nil {
		return err
	}

	if err := ch.Qos(prefetch, 0, false); err != nil {
		return err
	}

	deliveries, err := ch.Consume(queue, "", false, false, false, false, nil)

	if err != nil {
		return err
	}

	slog.Info("consuming", "queue", queue)

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("delivery channel closed")
			}

			b.handle(ctx, queue, d, h)
		}
	}
}

// Falha = basic.reject(requeue=true). Desde o RabbitMQ 4.3 só o reject conta para o
// x-delivery-limit (nack reentrega para sempre), então é ele que leva a mensagem à DLQ.
func (b *RabbitBus) handle(ctx context.Context, queue string, d amqp.Delivery, h Handler) {
	attempt := deliveryCount(d) + 1
	var env Envelope

	if err := json.Unmarshal(d.Body, &env); err != nil || env.Type == "" || env.MessageID == "" {
		slog.Error("poison message (invalid envelope), will be retried then sent to DLQ",
			"queue", queue, "attempt", attempt, "err", err)
		_ = d.Reject(true)
		return
	}

	if err := h(ctx, env); err != nil {
		slog.Error("handler failed, message will be redelivered (DLQ after limit)",
			"queue", queue, "type", env.Type, "messageId", env.MessageID,
			"correlationId", env.CorrelationID, "attempt", attempt, "err", err)
		_ = d.Reject(true)
		return
	}

	_ = d.Ack(false)
}

// deliveryCount lê o header que as quorum queues incrementam a cada reentrega.
func deliveryCount(d amqp.Delivery) int64 {
	switch v := d.Headers["x-delivery-count"].(type) {
	case int64:
		return v
	case int32:
		return int64(v)
	case int:
		return int64(v)
	default:
		return 0
	}
}

func (b *RabbitBus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reset()
	return nil
}

var _ Bus = (*RabbitBus)(nil)

func (b *RabbitBus) String() string { return fmt.Sprintf("rabbitmq(exchange=%s)", b.exchange) }
