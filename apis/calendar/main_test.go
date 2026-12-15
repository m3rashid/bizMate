package calendar

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSetupHTTPRegistersRoutes(t *testing.T) {
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/calendar", mux)

	routes := []struct {
		method  string
		target  string
		pattern string
	}{
		{http.MethodGet, "/api/calendar/feed/token", "GET /api/calendar/feed/{token}"},
		{http.MethodGet, "/api/ws/calendar/month", "GET /api/{workspaceId}/calendar/month"},
		{http.MethodGet, "/api/ws/calendar/single/abc", "GET /api/{workspaceId}/calendar/single/{eventId}"},
		{http.MethodPost, "/api/ws/calendar/delete/abc", "POST /api/{workspaceId}/calendar/delete/{eventId}"},
	}
	for _, route := range routes {
		if _, pattern := mux.Handler(httptest.NewRequest(route.method, route.target, nil)); pattern != route.pattern {
			t.Fatalf("%s %s matched %q, want %q", route.method, route.target, pattern, route.pattern)
		}
	}

	// the feed route is public and the token in the path is the credential
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/calendar/feed/not-a-token", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("invalid feed token = %d, want 404", response.Code)
	}
}
