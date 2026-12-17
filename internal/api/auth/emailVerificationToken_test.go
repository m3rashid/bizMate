package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/services/usertokens"

	"github.com/google/uuid"
)

func testEmailVerificationUser(passwordHash string) repository.User {
	return repository.User{
		ID:       uuid.New(),
		Email:    "alice@company.com",
		Password: passwordHash,
		Provider: repository.PROVIDER_CREDENTIALS,
	}
}

func TestEmailVerificationLinkCarriesTheToken(t *testing.T) {
	setPasswordResetTestEnv()
	user := testEmailVerificationUser("$2a$14$original-hash")
	token, err := usertokens.GenerateEmailVerification(user.ID, user.Email, user.Password)
	if err != nil {
		t.Fatal(err)
	}

	link := emailVerificationLink(token)
	if !strings.HasPrefix(link, "http://localhost:3000/auth/verify-email?token=") || !strings.Contains(link, token) {
		t.Fatalf("verification link does not carry the signed token: %s", link)
	}
}

func TestVerifyEmailRejectsInvalidTokensWithoutLeakingData(t *testing.T) {
	setPasswordResetTestEnv()
	mux := http.NewServeMux()
	mux.Handle("POST /verify-email", httpx.Handler(verifyEmail))

	for _, token := range []string{"", "not-a-token"} {
		body := `{"token":"` + token + `"}`
		req := httptest.NewRequest(http.MethodPost, "/verify-email", strings.NewReader(body))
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
		if payload.Success || payload.Message != "Invalid or expired verification link" || payload.Data != nil {
			t.Fatalf("invalid token %q: unexpected response %+v", token, payload)
		}
	}
}
