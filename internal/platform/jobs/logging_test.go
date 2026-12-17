package jobs

import (
	"testing"
	"time"

	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func TestLoggingDoesNotBlockWhenBufferIsFull(t *testing.T) {
	original := logsPs
	logsPs = &logPubSub{logs: make(chan mongostore.Log, 1)}
	t.Cleanup(func() { logsPs = original })

	LogInfo("test", "", uuid.Nil, repository.UserObjectType)

	done := make(chan struct{})
	go func() {
		// the buffer is full and nothing drains it: this must drop, not block
		LogInfo("test", "", uuid.Nil, repository.UserObjectType)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("logging must never block the caller")
	}
}

func TestLoggingWithoutPubSubDoesNotPanic(t *testing.T) {
	original := logsPs
	logsPs = nil
	t.Cleanup(func() { logsPs = original })

	LogError("test", "", uuid.Nil, repository.UserObjectType)
}
