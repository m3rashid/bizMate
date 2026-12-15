package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/utils"

	"github.com/google/uuid"
)

func TestWorkspaceHomeRouteRequiresAuth(t *testing.T) {
	isProduction := false
	original := utils.Env
	utils.Env.IsProduction = &isProduction
	t.Cleanup(func() { utils.Env = original })

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/dashboard", mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet,
		"/api/"+uuid.New().String()+"/dashboard/workspace-home",
		nil,
	))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}
