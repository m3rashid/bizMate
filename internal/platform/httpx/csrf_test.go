package httpx

import (
	"bizMate/internal/platform/env"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCSRFMiddleware(t *testing.T) {
	env.Env.FrontendOrigin = "https://app.example.com"

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	middleware := CSRF(env.Env.FrontendOrigin)(next)

	tests := []struct {
		name       string
		method     string
		cookie     string
		origin     string
		wantStatus int
	}{
		{"cookie from configured origin", http.MethodPost, "token=jwt", env.Env.FrontendOrigin, http.StatusNoContent},
		{"cookie from foreign origin", http.MethodPost, "token=jwt", "https://evil.example", http.StatusForbidden},
		{"cookie without origin", http.MethodPost, "token=jwt", "", http.StatusForbidden},
		{"bearer client without cookie", http.MethodPost, "", "", http.StatusNoContent},
		{"safe method is never blocked", http.MethodGet, "token=jwt", "", http.StatusNoContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/", nil)
			if test.cookie != "" {
				request.Header.Set("Cookie", test.cookie)
			}
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			response := httptest.NewRecorder()
			middleware.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
}
