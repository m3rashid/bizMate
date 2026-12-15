package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bizMate/utils"

	"github.com/google/uuid"
)

func setInviteTokenTestEnv() {
	utils.Env = utils.Environment{
		SessionSecret: "0123456789abcdef0123456789abcdef",
		FrontendUrl:   "http://localhost:3000",
	}
}

func TestAcceptingAnInviteWithoutTheEmailedTokenIsRejected(t *testing.T) {
	setInviteTokenTestEnv()
	userID := uuid.New()
	withIdentity := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := utils.AuthState{UserID: userID, Email: "alice@company.com"}
			next.ServeHTTP(w, r.WithContext(utils.WithAuth(r.Context(), state)))
		})
	}
	mux := http.NewServeMux()
	mux.Handle("POST /invites/respond", withIdentity(utils.Handler(acceptOrRejectWorkspaceInvite)))

	body := fmt.Sprintf(`{"inviteId":%q,"accepted":true}`, uuid.New())
	req := httptest.NewRequest(http.MethodPost, "/invites/respond", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("accepting without an invite token: got %d, want 400", recorder.Code)
	}
}
