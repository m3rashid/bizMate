package utils

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/i18n"
)

func TestHandlerRendersErrorEnvelope(t *testing.T) {
	tests := []struct {
		name        string
		lang        string
		handler     Handler
		wantStatus  int
		wantMessage string
	}{
		{
			name: "explicit message passes through",
			handler: func(http.ResponseWriter, *http.Request) error {
				return NewError(http.StatusBadRequest, "Invalid Role ID")
			},
			wantStatus:  http.StatusBadRequest,
			wantMessage: "Invalid Role ID",
		},
		{
			name:        "default status text is localized",
			lang:        "hi",
			handler:     func(http.ResponseWriter, *http.Request) error { return NewError(http.StatusUnauthorized) },
			wantStatus:  http.StatusUnauthorized,
			wantMessage: "अनधिकृत",
		},
		{
			name:        "internal errors never leak",
			handler:     func(http.ResponseWriter, *http.Request) error { return errors.New("pq: relation does not exist") },
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "Something went wrong!",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if test.lang != "" {
				request = request.WithContext(i18n.WithLang(request.Context(), test.lang))
			}
			response := httptest.NewRecorder()
			test.handler.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			var payload struct {
				Message string `json:"message"`
				Success bool   `json:"success"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("invalid JSON %q: %v", response.Body.String(), err)
			}
			if payload.Message != test.wantMessage {
				t.Fatalf("message = %q, want %q", payload.Message, test.wantMessage)
			}
			if payload.Success {
				t.Fatal("failure envelope must not be marked successful")
			}
		})
	}
}

func TestRequestIDContextRoundTrip(t *testing.T) {
	ctx := WithRequestID(t.Context(), "req-1")
	if got := RequestIDFromContext(ctx); got != "req-1" {
		t.Fatalf("request id = %q, want %q", got, "req-1")
	}
	if got := RequestIDFromContext(t.Context()); got != "" {
		t.Fatalf("missing request id = %q, want empty", got)
	}
}
