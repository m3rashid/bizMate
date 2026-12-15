package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bizMate/utils"
)

// credentialsRegister itself needs a database, so this covers the duplicate-email
// response it sends: success-shaped, no session, and no confirmation of the account.
func TestSendRegistrationEmailTakenDoesNotConfirmAccount(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("POST /register", utils.Handler(sendRegistrationEmailTaken))

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/register", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("duplicate signup status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if cookie := recorder.Header().Get("Set-Cookie"); cookie != "" {
		t.Fatalf("duplicate signup must not set a session cookie, got %q", cookie)
	}

	var body struct {
		Success bool        `json:"success"`
		Message string      `json:"message"`
		Data    interface{} `json:"data"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || body.Data != nil {
		t.Fatalf("duplicate signup = %+v, want a success-shaped response with no data", body)
	}
	if strings.Contains(strings.ToLower(body.Message), "already exists") {
		t.Fatalf("message %q confirms the account exists", body.Message)
	}
}
