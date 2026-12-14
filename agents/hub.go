package agents

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EventHub fans Postgres NOTIFY signals out to SSE listeners in this process.
// Every API instance listens on its own connection, so any instance can serve
// the stream regardless of where the worker ran.
type EventHub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan struct{}]struct{}
}

func NewEventHub() *EventHub {
	return &EventHub{subs: map[uuid.UUID]map[chan struct{}]struct{}{}}
}

// RunHub is the process-wide hub used by the SSE handler.
var RunHub = NewEventHub()

// Subscribe returns a wake-up channel and an unsubscribe function.
func (h *EventHub) Subscribe(runID uuid.UUID) (<-chan struct{}, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	channel := make(chan struct{}, 1)
	if h.subs[runID] == nil {
		h.subs[runID] = map[chan struct{}]struct{}{}
	}
	h.subs[runID][channel] = struct{}{}

	return channel, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs[runID], channel)
		if len(h.subs[runID]) == 0 {
			delete(h.subs, runID)
		}
	}
}

// Notify wakes every listener of a run without blocking.
func (h *EventHub) Notify(runID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for channel := range h.subs[runID] {
		select {
		case channel <- struct{}{}:
		default:
		}
	}
}

// ListenForRunNotifications holds one pool connection and dispatches NOTIFY
// payloads until the context is canceled.
func ListenForRunNotifications(ctx context.Context, pool *pgxpool.Pool) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return
	}

	go func() {
		defer conn.Release()
		if _, err := conn.Exec(ctx, "listen agent_run"); err != nil {
			return
		}
		for {
			notification, err := conn.Conn().WaitForNotification(ctx)
			if err != nil {
				return
			}
			if runID, err := uuid.Parse(notification.Payload); err == nil {
				RunHub.Notify(runID)
			}
		}
	}()
}
