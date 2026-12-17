package harness

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/internal/platform/env"
)

// Route is one HTTP method and path a mux should reject without credentials.
type Route struct {
	Method string
	Path   string
}

// UseTestEnv swaps the process-wide env.Env for one test and restores it on cleanup.
func UseTestEnv(t *testing.T, e env.Environment) {
	t.Helper()
	previous := env.Env
	env.Env = e
	t.Cleanup(func() { env.Env = previous })
}

// AssertRoutesUnauthorized fails unless every route answers 401 without credentials; base prefixes each path.
func AssertRoutesUnauthorized(t *testing.T, mux *http.ServeMux, base string, routes []Route) {
	t.Helper()
	for _, route := range routes {
		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, httptest.NewRequest(route.Method, base+route.Path, nil))
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
			}
		})
	}
}
