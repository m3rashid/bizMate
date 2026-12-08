package auth

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// credentialsRegister itself needs a database, so this covers the duplicate-email
// response it sends: success-shaped, no session, and no confirmation of the account.
func TestSendRegistrationEmailTakenDoesNotConfirmAccount(t *testing.T) {
	app := fiber.New()
	app.Post("/register", sendRegistrationEmailTaken)

	resp, err := app.Test(httptest.NewRequest(fiber.MethodPost, "/register", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("duplicate signup status = %d, want %d", resp.StatusCode, fiber.StatusOK)
	}
	if cookie := resp.Header.Get("Set-Cookie"); cookie != "" {
		t.Fatalf("duplicate signup must not set a session cookie, got %q", cookie)
	}

	var body struct {
		Success bool        `json:"success"`
		Message string      `json:"message"`
		Data    interface{} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || body.Data != nil {
		t.Fatalf("duplicate signup = %+v, want a success-shaped response with no data", body)
	}
	if strings.Contains(strings.ToLower(body.Message), "already exists") {
		t.Fatalf("message %q confirms the account exists", body.Message)
	}
}
