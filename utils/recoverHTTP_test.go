package utils

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRecoverRenders500Envelope(t *testing.T) {
	recoverLog = io.Discard
	t.Cleanup(func() { recoverLog = os.Stderr })

	handler := Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom: secret detail")
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	var payload struct {
		Message string `json:"message"`
		Success bool   `json:"success"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON %q: %v", response.Body.String(), err)
	}
	if payload.Success {
		t.Fatal("failure envelope must not be marked successful")
	}
	if payload.Message != "Something went wrong!" {
		t.Fatalf("message = %q, want %q", payload.Message, "Something went wrong!")
	}
	if strings.Contains(response.Body.String(), "secret detail") {
		t.Fatalf("panic value leaked into response: %q", response.Body.String())
	}
}
