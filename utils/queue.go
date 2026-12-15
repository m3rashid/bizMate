// The queue types are the shared transport seam for background jobs: the SQS
// implementation in production and the in-memory one in tests. Bodies are
// opaque so different job kinds (workflow runs, agent runs) can share them.

package utils

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// QueueMessage is a received body plus what SQS needs to delete or extend it.
type QueueMessage struct {
	Body          []byte
	ReceiptHandle string
	ReceiveCount  int
}

// Queue is the transport seam: the SQS implementation in production, the
// in-memory one in tests.
type Queue interface {
	Send(ctx context.Context, body []byte) error
	Receive(ctx context.Context, max int) ([]QueueMessage, error)
	Delete(ctx context.Context, receiptHandle string) error
	Extend(ctx context.Context, receiptHandle string, timeout time.Duration) error
}

// SQSQueue is one queue URL behind the Queue interface.
type SQSQueue struct {
	client *sqs.Client
	url    string
}

func NewSQSQueue(client *sqs.Client, url string) *SQSQueue {
	return &SQSQueue{client: client, url: url}
}

func (q *SQSQueue) Send(ctx context.Context, body []byte) error {
	_, err := q.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:    aws.String(q.url),
		MessageBody: aws.String(string(body)),
	})
	return err
}

func (q *SQSQueue) Receive(ctx context.Context, max int) ([]QueueMessage, error) {
	if max < 1 {
		max = 1
	}
	out, err := q.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:                    aws.String(q.url),
		MaxNumberOfMessages:         int32(max),
		WaitTimeSeconds:             20,
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{types.MessageSystemAttributeNameApproximateReceiveCount},
	})
	if err != nil {
		return nil, err
	}
	messages := make([]QueueMessage, 0, len(out.Messages))
	for _, message := range out.Messages {
		count, _ := strconv.Atoi(message.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)])
		messages = append(messages, QueueMessage{
			Body:          []byte(aws.ToString(message.Body)),
			ReceiptHandle: aws.ToString(message.ReceiptHandle),
			ReceiveCount:  count,
		})
	}
	return messages, nil
}

func (q *SQSQueue) Delete(ctx context.Context, receiptHandle string) error {
	_, err := q.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(q.url),
		ReceiptHandle: aws.String(receiptHandle),
	})
	return err
}

func (q *SQSQueue) Extend(ctx context.Context, receiptHandle string, timeout time.Duration) error {
	seconds := int32(timeout.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	_, err := q.client.ChangeMessageVisibility(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(q.url),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: seconds,
	})
	return err
}

// MemoryQueue is the in-memory Queue used by tests.
type MemoryQueue struct {
	mu       sync.Mutex
	bodies   [][]byte
	inflight map[string][]byte
	seq      int
}

func NewMemoryQueue() *MemoryQueue {
	return &MemoryQueue{inflight: map[string][]byte{}}
}

func (q *MemoryQueue) Send(_ context.Context, body []byte) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.bodies = append(q.bodies, append([]byte(nil), body...))
	return nil
}

func (q *MemoryQueue) Receive(_ context.Context, max int) ([]QueueMessage, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if max > len(q.bodies) {
		max = len(q.bodies)
	}
	messages := make([]QueueMessage, 0, max)
	for _, body := range q.bodies[:max] {
		q.seq++
		receipt := "receipt-" + strconv.Itoa(q.seq)
		q.inflight[receipt] = body
		messages = append(messages, QueueMessage{Body: body, ReceiptHandle: receipt, ReceiveCount: 1})
	}
	q.bodies = q.bodies[max:]
	return messages, nil
}

func (q *MemoryQueue) Delete(_ context.Context, receiptHandle string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.inflight, receiptHandle)
	return nil
}

func (q *MemoryQueue) Extend(_ context.Context, _ string, _ time.Duration) error {
	return nil
}

// Len reports queued (not in-flight) messages, for tests.
func (q *MemoryQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.bodies)
}
