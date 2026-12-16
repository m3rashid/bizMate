package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

var ErrElicitationTimeout = errors.New("elicitation timed out")

const elicitationPollInterval = 500 * time.Millisecond

type ElicitationRequest struct {
	ID      string          `json:"id"`
	Message string          `json:"message"`
	Schema  json.RawMessage `json:"schema,omitempty"`
}

type ElicitationResponse struct {
	Action  string          `json:"action"` // accept, decline, cancel
	Content json.RawMessage `json:"content,omitempty"`
}

// AnswerStore persists answers across API instances. *repository.Queries
// satisfies it; tests use a fake.
type AnswerStore interface {
	SaveElicitationAnswer(context.Context, repository.SaveElicitationAnswerParams) error
	GetElicitationAnswer(context.Context, repository.GetElicitationAnswerParams) ([]byte, error)
	DeleteElicitationAnswer(context.Context, repository.DeleteElicitationAnswerParams) error
}

type pendingElicitation struct {
	connectionID uuid.UUID
	channel      chan ElicitationResponse
}

// ElicitationBroker matches server-initiated elicitation requests with the
// client's answer. Answers that arrive on another API instance are persisted
// in the store and picked up by the waiting stream. Both paths are bound to
// the connection that asked, so another connection cannot answer for it.
type ElicitationBroker struct {
	mu      sync.Mutex
	pending map[string]pendingElicitation
}

func NewElicitationBroker() *ElicitationBroker {
	return &ElicitationBroker{pending: map[string]pendingElicitation{}}
}

func (b *ElicitationBroker) register(id string, connectionID uuid.UUID) <-chan ElicitationResponse {
	b.mu.Lock()
	defer b.mu.Unlock()
	channel := make(chan ElicitationResponse, 1)
	b.pending[id] = pendingElicitation{connectionID: connectionID, channel: channel}
	return channel
}

func (b *ElicitationBroker) unregister(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, id)
}

// Resolve delivers the client's answer. Without a local waiter it persists the
// answer so the instance holding the stream can complete the request.
func (b *ElicitationBroker) Resolve(ctx context.Context, store AnswerStore, id string, connectionID uuid.UUID, response ElicitationResponse) bool {
	b.mu.Lock()
	pending, ok := b.pending[id]
	if ok && pending.connectionID == connectionID {
		delete(b.pending, id)
	} else {
		ok = false
	}
	b.mu.Unlock()
	if ok {
		pending.channel <- response
		return true
	}
	if store == nil {
		return false
	}
	raw, err := json.Marshal(response)
	if err != nil {
		return false
	}
	return store.SaveElicitationAnswer(ctx, repository.SaveElicitationAnswerParams{ID: id, ConnectionID: connectionID, Answer: raw}) == nil
}

// Ask sends the request through send and waits for the answer or the timeout.
func (b *ElicitationBroker) Ask(ctx context.Context, store AnswerStore, connectionID uuid.UUID, send func(ElicitationRequest) error, request ElicitationRequest, timeout time.Duration) (ElicitationResponse, error) {
	channel := b.register(request.ID, connectionID)
	defer b.unregister(request.ID)

	if err := send(request); err != nil {
		return ElicitationResponse{}, err
	}

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(elicitationPollInterval)
	defer ticker.Stop()
	for {
		select {
		case response := <-channel:
			return response, nil
		case <-ticker.C:
			if store == nil {
				continue
			}
			key := repository.GetElicitationAnswerParams{ID: request.ID, ConnectionID: connectionID}
			raw, err := store.GetElicitationAnswer(ctx, key)
			if err != nil {
				continue
			}
			var response ElicitationResponse
			if json.Unmarshal(raw, &response) == nil {
				// one answer, one use
				_ = store.DeleteElicitationAnswer(ctx, repository.DeleteElicitationAnswerParams(key))
				return response, nil
			}
		case <-time.After(time.Until(deadline)):
			return ElicitationResponse{}, ErrElicitationTimeout
		case <-ctx.Done():
			return ElicitationResponse{}, ctx.Err()
		}
	}
}
