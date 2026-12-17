package httpx

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

func TestLoggerMatchesFiberFormat(t *testing.T) {
	var out bytes.Buffer
	handler := Logger(&out)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(RequestIDHeader, "req-1")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		} else {
			t.Error("wrapped writer dropped http.Flusher")
		}
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/tasks?page=1", nil))

	if !response.Flushed {
		t.Error("flush did not reach the underlying writer")
	}
	want := regexp.MustCompile(`^\d{2}:\d{2}:\d{2} 201 +\S+ POST /api/tasks req=req-1\n$`)
	if line := out.String(); !want.MatchString(line) {
		t.Fatalf("log line %q does not match %q", line, want)
	}
}
