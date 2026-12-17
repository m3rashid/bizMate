package mcp

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

type fakeStore struct {
	mu      sync.Mutex
	answers map[string][]byte
}

func answerKey(id string, connectionID uuid.UUID) string {
	return id + "|" + connectionID.String()
}

func (f *fakeStore) SaveElicitationAnswer(_ context.Context, arg repository.SaveElicitationAnswerParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[answerKey(arg.ID, arg.ConnectionID)] = arg.Answer
	return nil
}

func (f *fakeStore) GetElicitationAnswer(_ context.Context, arg repository.GetElicitationAnswerParams) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, ok := f.answers[answerKey(arg.ID, arg.ConnectionID)]
	if !ok {
		return nil, errors.New("no answer")
	}
	return raw, nil
}

func (f *fakeStore) DeleteElicitationAnswer(_ context.Context, arg repository.DeleteElicitationAnswerParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.answers, answerKey(arg.ID, arg.ConnectionID))
	return nil
}

func TestElicitationBrokerSharesAnswersAcrossInstances(t *testing.T) {
	store := &fakeStore{answers: map[string][]byte{}}
	waiting := NewElicitationBroker()
	other := NewElicitationBroker()
	connection := uuid.New()

	response, err := waiting.Ask(context.Background(), store, connection, func(request ElicitationRequest) error {
		go other.Resolve(context.Background(), store, request.ID, connection, ElicitationResponse{Action: "accept"})
		return nil
	}, ElicitationRequest{ID: "cross-instance"}, 2*time.Second)
	if err != nil || response.Action != "accept" {
		t.Fatalf("ask = %+v, %v", response, err)
	}

	// the persisted answer was consumed: a second poll finds nothing
	if _, err := store.GetElicitationAnswer(context.Background(), repository.GetElicitationAnswerParams{ID: "cross-instance", ConnectionID: connection}); err == nil {
		t.Fatal("answer should be deleted after it was consumed")
	}
}

func TestElicitationAnswerBelongsToItsConnection(t *testing.T) {
	store := &fakeStore{answers: map[string][]byte{}}
	waiting := NewElicitationBroker()
	other := NewElicitationBroker()
	asking, stranger := uuid.New(), uuid.New()

	_, err := waiting.Ask(context.Background(), store, asking, func(request ElicitationRequest) error {
		// another connection that learned the id answers first
		other.Resolve(context.Background(), store, request.ID, stranger, ElicitationResponse{Action: "accept"})
		return nil
	}, ElicitationRequest{ID: "shared-id"}, 100*time.Millisecond)
	if !errors.Is(err, ErrElicitationTimeout) {
		t.Fatalf("err = %v, want timeout: a foreign connection must not answer", err)
	}
}

func TestElicitationBrokerRoundTrip(t *testing.T) {
	broker := NewElicitationBroker()
	connection := uuid.New()

	response, err := broker.Ask(context.Background(), nil, connection, func(request ElicitationRequest) error {
		go broker.Resolve(context.Background(), nil, request.ID, connection, ElicitationResponse{Action: "accept"})
		return nil
	}, ElicitationRequest{ID: "1", Message: "approve?"}, time.Second)
	if err != nil || response.Action != "accept" {
		t.Fatalf("ask = %+v, %v", response, err)
	}

	if broker.Resolve(context.Background(), nil, "unknown", connection, ElicitationResponse{}) {
		t.Fatal("resolved an unknown request")
	}
}

func TestElicitationBrokerTimesOut(t *testing.T) {
	broker := NewElicitationBroker()
	connection := uuid.New()
	_, err := broker.Ask(context.Background(), nil, connection, func(ElicitationRequest) error { return nil }, ElicitationRequest{ID: "2"}, 10*time.Millisecond)
	if !errors.Is(err, ErrElicitationTimeout) {
		t.Fatalf("err = %v, want timeout", err)
	}

	if broker.Resolve(context.Background(), nil, "2", connection, ElicitationResponse{}) {
		t.Fatal("timed-out request is still registered")
	}
}
