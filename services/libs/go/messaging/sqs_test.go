package messaging

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type testQueue struct {
	queueClient
	cancel      context.CancelFunc
	body        string
	received    bool
	deleted     bool
	deleteError error
	name        string
	retryDelay  int32
	retried     bool
}

func (q *testQueue) GetQueueUrl(_ context.Context, in *sqs.GetQueueUrlInput, _ ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error) {
	q.name = aws.ToString(in.QueueName)
	return &sqs.GetQueueUrlOutput{QueueUrl: aws.String("http://queue")}, nil
}

func (q *testQueue) ReceiveMessage(_ context.Context, _ *sqs.ReceiveMessageInput, _ ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	if q.received {
		q.cancel()
		return nil, context.Canceled
	}

	q.received = true
	return &sqs.ReceiveMessageOutput{Messages: []types.Message{{Body: aws.String(q.body), ReceiptHandle: aws.String("receipt")}}}, nil
}

func (q *testQueue) DeleteMessage(_ context.Context, _ *sqs.DeleteMessageInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	q.deleted = true
	return &sqs.DeleteMessageOutput{}, q.deleteError
}

func (q *testQueue) ChangeMessageVisibility(_ context.Context, in *sqs.ChangeMessageVisibilityInput, _ ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityOutput, error) {
	q.retried = in.VisibilityTimeout == q.retryDelay

	return &sqs.ChangeMessageVisibilityOutput{}, nil
}

func TestSQSConfirmsOnlySuccessfulHandlers(t *testing.T) {
	for _, tc := range []struct {
		name, body      string
		handlerError    error
		called, deleted bool
	}{
		{"success", `{"messageId":"m1","type":"VideoPublished"}`, nil, true, true},
		{"transaction failure", `{"messageId":"m1","type":"VideoPublished"}`, errors.New("rollback"), true, false},
		{"invalid JSON", `{`, nil, false, false},
		{"missing identity", `{"type":"VideoPublished"}`, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			queue := &testQueue{cancel: cancel, body: tc.body, retryDelay: 3}

			bus := &SQSBus{queues: queue, timing: SQSTiming{Visibility: 30, RetryDelay: 3}}

			called := false
			bus.consume(ctx, "quota.events", func(context.Context, Envelope) error {
				called = true
				return tc.handlerError
			})

			if queue.name != "quota-events" || called != tc.called || queue.deleted != tc.deleted {
				t.Fatalf("queue=%s called=%v deleted=%v", queue.name, called, queue.deleted)
			}

			// Falha (ou mensagem venenosa) volta para a fila após o atraso curto, não após a visibilidade inteira.
			if queue.retried == tc.deleted {
				t.Fatalf("retried=%v deleted=%v", queue.retried, queue.deleted)
			}
		})
	}
}
