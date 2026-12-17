package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/services/usertokens"

	"github.com/google/uuid"
)

func setPasswordResetTestEnv() {
	// keep values the harness already set: overwriting the session secret would invalidate every token minted before this.
	if env.Env.SessionSecret == "" {
		env.Env.SessionSecret = "0123456789abcdef0123456789abcdef"
	}
	if env.Env.FrontendUrl == "" {
		env.Env.FrontendUrl = "http://localhost:3000"
	}
	env.Env.IsProduction = false
}

func testPasswordResetUser(passwordHash string) repository.User {
	return repository.User{
		ID:       uuid.New(),
		Email:    "alice@company.com",
		Password: passwordHash,
		Provider: repository.PROVIDER_CREDENTIALS,
	}
}

func TestPasswordResetLinkCarriesTheToken(t *testing.T) {
	setPasswordResetTestEnv()
	user := testPasswordResetUser("$2a$14$original-hash")
	token, err := usertokens.GeneratePasswordReset(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	link := passwordResetLink(token)
	if !strings.HasPrefix(link, "http://localhost:3000/auth/reset-password?token=") || !strings.Contains(link, token) {
		t.Fatalf("password reset link does not carry the signed token: %s", link)
	}
}

func TestResetPasswordRejectsInvalidTokensWithoutLeakingData(t *testing.T) {
	setPasswordResetTestEnv()
	mux := http.NewServeMux()
	mux.Handle("POST /reset-password", httpx.Handler(resetPassword))

	for _, token := range []string{"", "not-a-token"} {
		body := `{"token":"` + token + `","password":"new-password"}`
		req := httptest.NewRequest(http.MethodPost, "/reset-password", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("invalid token %q: got %d, want 400", token, recorder.Code)
		}

		payload := struct {
			Success bool        `json:"success"`
			Message string      `json:"message"`
			Data    interface{} `json:"data"`
		}{}
		if err := json.NewDecoder(recorder.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Success || payload.Message != "Invalid or expired reset link" || payload.Data != nil {
			t.Fatalf("invalid token %q: unexpected response %+v", token, payload)
		}
	}
}
