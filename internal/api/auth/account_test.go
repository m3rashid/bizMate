package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/accounts"
)

func TestCheckReauthRequiresProofForCredentials(t *testing.T) {
	hash, err := accounts.HashPassword("correct-password")
	if err != nil {
		t.Fatal(err)
	}
	user := repository.User{Provider: repository.PROVIDER_CREDENTIALS, Password: hash}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if err := checkReauth(r, nil, user, "wrong-password"); err == nil {
			t.Error("a wrong password must be rejected")
		}
		if err := checkReauth(r, nil, user, "correct-password"); err != nil {
			t.Errorf("the correct password must be accepted, got %v", err)
		}

		// OAuth accounts have no local password: without a second factor there is nothing to re-check.
		oauth := repository.User{Provider: repository.PROVIDER_GOOGLE}
		if err := checkReauth(r, nil, oauth, ""); err != nil {
			t.Errorf("an OAuth account without 2FA must pass, got %v", err)
		}
		w.WriteHeader(http.StatusOK)
	})

	// bcrypt at the production cost takes over a second
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("got status %d", response.Code)
	}
}
