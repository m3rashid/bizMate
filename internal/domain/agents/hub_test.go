package agents

import (
	"testing"

	"github.com/google/uuid"
)

func TestEventHubNotifiesAndCleansUp(t *testing.T) {
	hub := NewEventHub()
	runID := uuid.New()

	first, unsubscribeFirst := hub.Subscribe(runID)
	second, _ := hub.Subscribe(runID)

	hub.Notify(runID)
	for index, channel := range []<-chan struct{}{first, second} {
		select {
		case <-channel:
		default:
			t.Fatalf("subscriber %d was not notified", index)
		}
	}

	// a second notify with nobody reading must not block
	hub.Notify(runID)

	unsubscribeFirst()
	hub.mu.Lock()
	remaining := len(hub.subs[runID])
	hub.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("remaining subscribers = %d, want 1", remaining)
	}
}
