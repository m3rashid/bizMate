package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

var ErrElicitationTimeout = errors.New("elicitation timed out")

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
// client's answer, which arrives on a separate HTTP request.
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

// Resolve delivers the client's answer and reports whether one was waiting.
func (b *ElicitationBroker) Resolve(id string, response ElicitationResponse) bool {
	b.mu.Lock()
	channel, ok := b.pending[id]
	delete(b.pending, id)
	b.mu.Unlock()
	if !ok {
		return false
	}
	channel <- response
	return true
}

// Ask sends the request through send and waits for the answer or the timeout.
func (b *ElicitationBroker) Ask(ctx context.Context, send func(ElicitationRequest) error, request ElicitationRequest, timeout time.Duration) (ElicitationResponse, error) {
	channel := b.register(request.ID)
	defer b.unregister(request.ID)

	if err := send(request); err != nil {
		return ElicitationResponse{}, err
	}

	select {
	case response := <-channel:
		return response, nil
	case <-time.After(timeout):
		return ElicitationResponse{}, ErrElicitationTimeout
	case <-ctx.Done():
		return ElicitationResponse{}, ctx.Err()
	}
}
