package workflow

import (
	"context"
	"testing"

	"bizMate/internal/platform/jobs"
)

func TestMemoryQueueRoundTrip(t *testing.T) {
	queue := jobs.NewMemoryQueue()
	ctx := context.Background()

	if _, err := queue.Receive(ctx, 5); err != nil {
		t.Fatalf("receive from empty queue: %v", err)
	}
	if err := queue.Send(ctx, encodeJob(Job{RunID: "run-1", WorkspaceID: "ws-1"})); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := queue.Send(ctx, encodeJob(Job{RunID: "run-2", WorkspaceID: "ws-1"})); err != nil {
		t.Fatalf("send: %v", err)
	}

	messages, err := queue.Receive(ctx, 1)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(messages))
	}
	job, ok := decodeJob(messages[0].Body)
	if !ok || job.RunID != "run-1" || job.WorkspaceID != "ws-1" {
		t.Fatalf("unexpected first message: %+v", job)
	}
	if queue.Len() != 1 {
		t.Fatalf("one message should remain queued, got %d", queue.Len())
	}
	if err := queue.Delete(ctx, messages[0].ReceiptHandle); err != nil {
		t.Fatalf("delete: %v", err)
	}

	rest, err := queue.Receive(ctx, 5)
	if err != nil || len(rest) != 1 {
		t.Fatalf("unexpected remaining messages: %+v, err %v", rest, err)
	}
	if job, ok := decodeJob(rest[0].Body); !ok || job.RunID != "run-2" {
		t.Fatalf("unexpected remaining message: %+v", job)
	}
}

func TestDecodeJobRejectsMalformedBodies(t *testing.T) {
	cases := [][]byte{
		[]byte("not json"),
		[]byte(`{"run_id":"run-1"}`),
		[]byte(`{"workspace_id":"ws-1"}`),
	}
	for _, body := range cases {
		if _, ok := decodeJob(body); ok {
			t.Errorf("accepted malformed body %q", body)
		}
	}
}
