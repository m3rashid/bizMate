package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"

	"github.com/google/uuid"
)

func setInviteTokenTestEnv() {
	env.Env = env.Environment{
		SessionSecret: "0123456789abcdef0123456789abcdef",
		FrontendUrl:   "http://localhost:3000",
	}
}

func TestAcceptingAnInviteWithoutTheEmailedTokenIsRejected(t *testing.T) {
	setInviteTokenTestEnv()
	userID := uuid.New()
	withIdentity := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := authn.AuthState{UserID: userID, Email: "alice@company.com"}
			next.ServeHTTP(w, r.WithContext(authn.WithAuth(r.Context(), state)))
		})
	}
	mux := http.NewServeMux()
	mux.Handle("POST /invites/respond", withIdentity(httpx.Handler(acceptOrRejectWorkspaceInvite)))

	body := fmt.Sprintf(`{"inviteId":%q,"accepted":true}`, uuid.New())
	req := httptest.NewRequest(http.MethodPost, "/invites/respond", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("accepting without an invite token: got %d, want 400", recorder.Code)
	}
}
