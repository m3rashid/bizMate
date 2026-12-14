package mcp

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestElicitationBrokerRoundTrip(t *testing.T) {
	broker := NewElicitationBroker()

	response, err := broker.Ask(context.Background(), func(request ElicitationRequest) error {
		go broker.Resolve(request.ID, ElicitationResponse{Action: "accept"})
		return nil
	}, ElicitationRequest{ID: "1", Message: "approve?"}, time.Second)
	if err != nil || response.Action != "accept" {
		t.Fatalf("ask = %+v, %v", response, err)
	}

	if broker.Resolve("unknown", ElicitationResponse{}) {
		t.Fatal("resolved an unknown request")
	}
}

func TestElicitationBrokerTimesOut(t *testing.T) {
	broker := NewElicitationBroker()
	_, err := broker.Ask(context.Background(), func(ElicitationRequest) error { return nil }, ElicitationRequest{ID: "2"}, 10*time.Millisecond)
	if !errors.Is(err, ErrElicitationTimeout) {
		t.Fatalf("err = %v, want timeout", err)
	}

	if broker.Resolve("2", ElicitationResponse{}) {
		t.Fatal("timed-out request is still registered")
	}
}
