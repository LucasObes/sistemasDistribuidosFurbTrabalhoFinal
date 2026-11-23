package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

// SQSBus publica em tópicos por tipo e consome filas provisionadas externamente.
type SQSBus struct {
	topics      topicPublisher
	queues      queueClient
	topicPrefix string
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

func NewSQSBus(endpoint, region, topicPrefix string) (*SQSBus, error) {
	if topicPrefix == "" {
		return nil, fmt.Errorf("SNS_TOPIC_PREFIX is required")
	}

	cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(region))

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

		slog.Error("SQS consumer retry", "queue", queue, "err", err)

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

	for ctx.Err() == nil {
		batch, err := b.queues.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{QueueUrl: resolved.QueueUrl, MaxNumberOfMessages: 1, WaitTimeSeconds: 20, VisibilityTimeout: 60})

		if err != nil {
			return err
		}

		for _, msg := range batch.Messages {
			var env Envelope
			err := json.Unmarshal([]byte(aws.ToString(msg.Body)), &env)

			if err == nil && (env.MessageID == "" || env.Type == "") {
				err = ErrInvalidPayload
			}

			if err == nil {
				workCtx, cancel := context.WithCancel(ctx)
				done := make(chan struct{})

				go func() {
					defer close(done)
					ticker := time.NewTicker(20 * time.Second)
					defer ticker.Stop()

					for {
						select {
						case <-workCtx.Done():
							return
						case <-ticker.C:
							_, renewErr := b.queues.ChangeMessageVisibility(workCtx, &sqs.ChangeMessageVisibilityInput{QueueUrl: resolved.QueueUrl, ReceiptHandle: msg.ReceiptHandle, VisibilityTimeout: 60})

							if renewErr != nil {
								slog.Warn("SQS visibility renewal failed", "err", renewErr)
								cancel()
								return
							}
						}
					}
				}()

				err = h(workCtx, env)

				if err == nil {
					err = workCtx.Err()
				}

				cancel()
				<-done
			}

			if err != nil {
				slog.Error("SQS message failed; awaiting redelivery", "messageId", env.MessageID, "err", err)
				continue
			}

			if _, err = b.queues.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: resolved.QueueUrl, ReceiptHandle: msg.ReceiptHandle}); err != nil {
				return err
			}
		}
	}

	return ctx.Err()
}

func (b *SQSBus) Close() error { return nil }
