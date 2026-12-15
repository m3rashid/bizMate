package utils

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPRequestIDIsSetAndUnique(t *testing.T) {
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set(RequestIDHeader, "spoofed")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		header := response.Header().Get(RequestIDHeader)
		if header == "" {
			t.Fatal("response must carry the request id header")
		}
		if header == "spoofed" {
			t.Fatal("inbound request id must be ignored")
		}
		if seen[header] {
			t.Fatalf("request id %q reused across requests", header)
		}
		seen[header] = true
	}
}
