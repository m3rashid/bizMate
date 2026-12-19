package oauth

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	oauthdomain "bizMate/internal/services/oauth"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func TestSetupHTTPWellKnownRoutes(t *testing.T) {
	mux := http.NewServeMux()
	SetupHTTP(mux)
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, rec.Code)
		}
	}
}

func TestIntersectScopes(t *testing.T) {
	got := oauthdomain.IntersectScopes([]string{"mcp:read", "mcp:act"}, []string{"mcp:read", "offline_access"})
	if len(got) != 1 || got[0] != "mcp:read" {
		t.Fatalf("got %v, want [mcp:read]", got)
	}
	if got := oauthdomain.IntersectScopes(nil, []string{"mcp:read"}); len(got) != 0 {
		t.Fatalf("got %v, want empty", got)
	}
}
