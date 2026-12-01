package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// SQSBus publica em tópicos SNS por tipo de evento e consome filas SQS provisionadas
// externamente (infra/ministack/provision.py). Cada fila assina os tópicos que lhe interessam.
//
// Reentrega e DLQ: a mensagem só é apagada depois que o handler confirma a transação.
// Em caso de falha ela volta para a fila após RetryDelay segundos; a fila manda para a DLQ
// depois de maxReceiveCount recebimentos (F4). Se o consumidor morrer no meio (F2), ela
// reaparece quando a visibilidade expira.
// longPollSeconds é curto de propósito: quando uma tarefa é encerrada, o emulador ainda pode
// entregar uma mensagem ao long poll aberto por ela, e essa mensagem some até a visibilidade expirar.
const longPollSeconds = 2

type SQSBus struct {
	topics      topicPublisher
	queues      queueClient
	topicPrefix string
	timing      SQSTiming
}

// SQSTiming controla a visibilidade da mensagem em processamento e o atraso da nova tentativa.
type SQSTiming struct {
	Visibility int32
	RetryDelay int32
}

type topicPublisher interface {
	Publish(context.Context, *sns.PublishInput, ...func(*sns.Options)) (*sns.PublishOutput, error)
}

type queueClient interface {
	GetQueueUrl(context.Context, *sqs.GetQueueUrlInput, ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error)
	ReceiveMessage(context.Context, *sqs.ReceiveMessageInput, ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(context.Context, *sqs.DeleteMessageInput, ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
	ChangeMessageVisibility(context.Context, *sqs.ChangeMessageVisibilityInput, ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityOutput, error)
}

func NewSQSBus(endpoint, region, topicPrefix string, timing SQSTiming) (*SQSBus, error) {
	if topicPrefix == "" {
		return nil, fmt.Errorf("SNS_TOPIC_PREFIX is required")
	}

	// Prazo para a resposta (maior que o long poll): se o broker sumir da rede, a chamada falha e o
	// consumidor reconecta, em vez de ficar pendurado numa conexão morta (R6/F6).
	httpClient := awshttp.NewBuildableClient().WithTransportOptions(func(t *http.Transport) {
		t.ResponseHeaderTimeout = (longPollSeconds + 10) * time.Second
	})

	cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(region), config.WithHTTPClient(httpClient))

	if err != nil {
		return nil, err
	}

	return &SQSBus{
		topics: sns.NewFromConfig(cfg, func(o *sns.Options) {
			if endpoint != "" {
				o.BaseEndpoint = aws.String(endpoint)
			}
		}),
		queues: sqs.NewFromConfig(cfg, func(o *sqs.Options) {
			if endpoint != "" {
				o.BaseEndpoint = aws.String(endpoint)
			}
		}),
		topicPrefix: topicPrefix,
		timing:      timing,
	}, nil
}

func (b *SQSBus) Publish(ctx context.Context, env Envelope) error {
	body, err := json.Marshal(env)

	if err != nil {
		return err
	}

	_, err = b.topics.Publish(ctx, &sns.PublishInput{TopicArn: aws.String(b.topicPrefix + env.Type), Message: aws.String(string(body))})

	return err
}

func (b *SQSBus) Consume(ctx context.Context, queue string, prefetch int, h Handler) {
	for ctx.Err() == nil {
		err := b.consume(ctx, queue, h)

		if ctx.Err() != nil {
			return
		}

		slog.Warn("broker connection lost, reconnecting in 2s", "queue", queue, "err", err)

		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (b *SQSBus) consume(ctx context.Context, queue string, h Handler) error {
	resolved, err := b.queues.GetQueueUrl(ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(strings.ReplaceAll(queue, ".", "-"))})

	if err != nil {
		return err
	}

	slog.Info("consuming", "queue", queue)

	for ctx.Err() == nil {
		batch, err := b.queues.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl: resolved.QueueUrl, MaxNumberOfMessages: 1, WaitTimeSeconds: longPollSeconds,
			VisibilityTimeout:           b.timing.Visibility,
			MessageSystemAttributeNames: []types.MessageSystemAttributeName{types.MessageSystemAttributeNameApproximateReceiveCount},
		})

		if err != nil {
			return err
		}

		for _, msg := range batch.Messages {
			if err := b.handle(ctx, queue, resolved.QueueUrl, msg, h); err != nil {
				return err
			}
		}
	}

	return ctx.Err()
}

// handle processa uma mensagem. Só devolve erro quando a conversa com o SQS falha.
func (b *SQSBus) handle(ctx context.Context, queue string, url *string, msg types.Message, h Handler) error {
	attempt, _ := strconv.Atoi(msg.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)])
	var env Envelope
	err := json.Unmarshal([]byte(aws.ToString(msg.Body)), &env)

	if err == nil && (env.MessageID == "" || env.Type == "") {
		err = ErrInvalidPayload
	}

	if err != nil {
		slog.Error("poison message (invalid envelope), will be retried then sent to DLQ",
			"queue", queue, "attempt", attempt, "err", err)

		b.retryLater(ctx, url, msg)

		return nil
	}

	if err := b.runWithHeartbeat(ctx, url, msg, env, h); err != nil {
		slog.Error("handler failed, message will be redelivered (DLQ after limit)",
			"queue", queue, "type", env.Type, "messageId", env.MessageID,
			"correlationId", env.CorrelationID, "attempt", attempt, "err", err)
		b.retryLater(ctx, url, msg)

		return nil
	}

	_, err = b.queues.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: url, ReceiptHandle: msg.ReceiptHandle})

	return err
}

// runWithHeartbeat renova a visibilidade enquanto o handler trabalha, para que um scan
// demorado não seja entregue a outra réplica no meio do processamento.
func (b *SQSBus) runWithHeartbeat(ctx context.Context, url *string, msg types.Message, env Envelope, h Handler) error {
	workCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		ticker := time.NewTicker(time.Duration(max(b.timing.Visibility/3, 1)) * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-workCtx.Done():
				return
			case <-ticker.C:
				_, err := b.queues.ChangeMessageVisibility(workCtx, &sqs.ChangeMessageVisibilityInput{
					QueueUrl: url, ReceiptHandle: msg.ReceiptHandle, VisibilityTimeout: b.timing.Visibility})

				if err != nil {
					slog.Warn("SQS visibility renewal failed", "err", err)
					cancel()

					return
				}
			}
		}
	}()

	err := h(workCtx, env)

	if err == nil {
		err = workCtx.Err()
	}

	cancel()
	<-done

	return err
}

// retryLater devolve a mensagem à fila depois de RetryDelay segundos (em vez de esperar a
// visibilidade inteira). A própria fila conta os recebimentos e aplica a DLQ.
// Também roda no desligamento (SIGTERM): por isso ignora o cancelamento do contexto e
// libera a mensagem para outra réplica na hora, em vez de deixá-la presa até a visibilidade expirar.
func (b *SQSBus) retryLater(ctx context.Context, url *string, msg types.Message) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	_, err := b.queues.ChangeMessageVisibility(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl: url, ReceiptHandle: msg.ReceiptHandle, VisibilityTimeout: b.timing.RetryDelay})

	if err != nil {
		slog.Warn("could not shorten visibility; message returns after the visibility timeout", "err", err)
	}
}

func (b *SQSBus) Close() error { return nil }
