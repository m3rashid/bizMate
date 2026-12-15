package utils

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTimeoutCancelsHandlerContext(t *testing.T) {
	var contextErr error
	handler := Timeout(20 * time.Millisecond)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		contextErr = r.Context().Err()
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !errors.Is(contextErr, context.DeadlineExceeded) {
		t.Fatalf("context error = %v, want deadline exceeded", contextErr)
	}
}

func TestTimeoutKeepsStreamingWrites(t *testing.T) {
	response := httptest.NewRecorder()
	handler := Timeout(time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("chunk"))
	}))

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Body.String() != "chunk" {
		t.Fatalf("body = %q, want the handler's write to pass through unbuffered", response.Body.String())
	}
}
