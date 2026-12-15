package oauth

import (
	"os"
	"testing"

	"bizMate/infra/test/harness"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func TestIntersectScopes(t *testing.T) {
	got := intersectScopes([]string{"mcp:read", "mcp:act"}, []string{"mcp:read", "offline_access"})
	if len(got) != 1 || got[0] != "mcp:read" {
		t.Fatalf("got %v, want [mcp:read]", got)
	}
	if got := intersectScopes(nil, []string{"mcp:read"}); len(got) != 0 {
		t.Fatalf("got %v, want empty", got)
	}
}
