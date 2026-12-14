package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"bizMate/repository"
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

// ElicitationBroker matches server-initiated elicitation requests with the
// client's answer. Answers that arrive on another API instance are persisted
// in Postgres and picked up by the waiting stream.
type ElicitationBroker struct {
	mu      sync.Mutex
	pending map[string]chan ElicitationResponse
}

func NewElicitationBroker() *ElicitationBroker {
	return &ElicitationBroker{pending: map[string]chan ElicitationResponse{}}
}

func (b *ElicitationBroker) register(id string) <-chan ElicitationResponse {
	b.mu.Lock()
	defer b.mu.Unlock()
	channel := make(chan ElicitationResponse, 1)
	b.pending[id] = channel
	return channel
}

func (b *ElicitationBroker) unregister(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, id)
}

// Resolve delivers the client's answer. Without a local waiter it persists the
// answer so the instance holding the stream can complete the request.
func (b *ElicitationBroker) Resolve(ctx context.Context, q *repository.Queries, id string, response ElicitationResponse) bool {
	b.mu.Lock()
	channel, ok := b.pending[id]
	delete(b.pending, id)
	b.mu.Unlock()
	if ok {
		channel <- response
		return true
	}
	if q == nil {
		return false
	}
	raw, err := json.Marshal(response)
	if err != nil {
		return false
	}
	return q.SaveElicitationAnswer(ctx, repository.SaveElicitationAnswerParams{ID: id, Answer: raw}) == nil
}

// Ask sends the request through send and waits for the answer or the timeout.
func (b *ElicitationBroker) Ask(ctx context.Context, q *repository.Queries, send func(ElicitationRequest) error, request ElicitationRequest, timeout time.Duration) (ElicitationResponse, error) {
	channel := b.register(request.ID)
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
			if q == nil {
				continue
			}
			raw, err := q.GetElicitationAnswer(ctx, request.ID)
			if err != nil {
				continue
			}
			var response ElicitationResponse
			if json.Unmarshal(raw, &response) == nil {
				return response, nil
			}
		case <-time.After(time.Until(deadline)):
			return ElicitationResponse{}, ErrElicitationTimeout
		case <-ctx.Done():
			return ElicitationResponse{}, ctx.Err()
		}
	}
}
