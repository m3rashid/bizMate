package mcp

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"bizMate/repository"
)

type fakeStore struct {
	mu      sync.Mutex
	answers map[string][]byte
}

func (f *fakeStore) SaveElicitationAnswer(_ context.Context, arg repository.SaveElicitationAnswerParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[arg.ID] = arg.Answer
	return nil
}

func (f *fakeStore) GetElicitationAnswer(_ context.Context, id string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, ok := f.answers[id]
	if !ok {
		return nil, errors.New("no answer")
	}
	return raw, nil
}

func TestElicitationBrokerSharesAnswersAcrossInstances(t *testing.T) {
	store := &fakeStore{answers: map[string][]byte{}}
	waiting := NewElicitationBroker()
	other := NewElicitationBroker()

	response, err := waiting.Ask(context.Background(), store, func(request ElicitationRequest) error {
		go other.Resolve(context.Background(), store, request.ID, ElicitationResponse{Action: "accept"})
		return nil
	}, ElicitationRequest{ID: "cross-instance"}, 2*time.Second)
	if err != nil || response.Action != "accept" {
		t.Fatalf("ask = %+v, %v", response, err)
	}
}

func TestElicitationBrokerRoundTrip(t *testing.T) {
	broker := NewElicitationBroker()

	response, err := broker.Ask(context.Background(), nil, func(request ElicitationRequest) error {
		go broker.Resolve(context.Background(), nil, request.ID, ElicitationResponse{Action: "accept"})
		return nil
	}, ElicitationRequest{ID: "1", Message: "approve?"}, time.Second)
	if err != nil || response.Action != "accept" {
		t.Fatalf("ask = %+v, %v", response, err)
	}

	if broker.Resolve(context.Background(), nil, "unknown", ElicitationResponse{}) {
		t.Fatal("resolved an unknown request")
	}
}

func TestElicitationBrokerTimesOut(t *testing.T) {
	broker := NewElicitationBroker()
	_, err := broker.Ask(context.Background(), nil, func(ElicitationRequest) error { return nil }, ElicitationRequest{ID: "2"}, 10*time.Millisecond)
	if !errors.Is(err, ErrElicitationTimeout) {
		t.Fatalf("err = %v, want timeout", err)
	}

	if broker.Resolve(context.Background(), nil, "2", ElicitationResponse{}) {
		t.Fatal("timed-out request is still registered")
	}
}
