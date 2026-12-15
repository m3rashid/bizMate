package utils

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// The expected headers are Fiber's cors behavior with one allowed origin and
// credentials enabled, which the net/http port was verified against before
// Fiber was removed.
func TestCORS(t *testing.T) {
	const allowedOrigin = "https://app.example.com"

	handler := CORS([]string{allowedOrigin}, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name           string
		method         string
		origin         string
		requestMethod  string
		requestHeaders string
		wantStatus     int
		wantHeaders    map[string]string
	}{
		{
			name:       "GET allowed origin",
			method:     http.MethodGet,
			origin:     allowedOrigin,
			wantStatus: http.StatusOK,
			wantHeaders: map[string]string{
				"Vary":                             "Origin",
				"Access-Control-Allow-Origin":      allowedOrigin,
				"Access-Control-Allow-Credentials": "true",
			},
		},
		{
			name:        "GET foreign origin",
			method:      http.MethodGet,
			origin:      "https://evil.example.com",
			wantStatus:  http.StatusOK,
			wantHeaders: map[string]string{"Vary": "Origin"},
		},
		{
			name:        "GET without origin",
			method:      http.MethodGet,
			wantStatus:  http.StatusOK,
			wantHeaders: map[string]string{"Vary": "Origin"},
		},
		{
			name:           "OPTIONS preflight allowed origin",
			method:         http.MethodOptions,
			origin:         allowedOrigin,
			requestMethod:  http.MethodGet,
			requestHeaders: "Content-Type",
			wantStatus:     http.StatusNoContent,
			wantHeaders: map[string]string{
				"Vary":                             "Access-Control-Request-Method, Access-Control-Request-Headers, Origin",
				"Access-Control-Allow-Origin":      allowedOrigin,
				"Access-Control-Allow-Credentials": "true",
				"Access-Control-Allow-Methods":     "GET,POST,HEAD,PUT,DELETE,PATCH",
				"Access-Control-Allow-Headers":     "Content-Type",
			},
		},
		{
			name:           "OPTIONS preflight foreign origin",
			method:         http.MethodOptions,
			origin:         "https://evil.example.com",
			requestMethod:  http.MethodGet,
			requestHeaders: "Content-Type",
			wantStatus:     http.StatusNoContent,
			wantHeaders: map[string]string{
				"Vary":                         "Access-Control-Request-Method, Access-Control-Request-Headers, Origin",
				"Access-Control-Allow-Methods": "GET,POST,HEAD,PUT,DELETE,PATCH",
				"Access-Control-Allow-Headers": "Content-Type",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, "/", nil)
			if tt.origin != "" {
				request.Header.Set("Origin", tt.origin)
			}
			if tt.requestMethod != "" {
				request.Header.Set("Access-Control-Request-Method", tt.requestMethod)
			}
			if tt.requestHeaders != "" {
				request.Header.Set("Access-Control-Request-Headers", tt.requestHeaders)
			}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if got := corsResponseHeaders(recorder.Header()); !reflect.DeepEqual(got, tt.wantHeaders) {
				t.Fatalf("CORS headers mismatch:\ngot:  %v\nwant: %v", got, tt.wantHeaders)
			}
		})
	}
}

func corsResponseHeaders(header http.Header) map[string]string {
	headers := map[string]string{}
	for key, values := range header {
		canonical := http.CanonicalHeaderKey(key)
		if canonical == "Vary" || strings.HasPrefix(canonical, "Access-Control-") {
			headers[canonical] = strings.Join(values, ", ")
		}
	}
	return headers
}
