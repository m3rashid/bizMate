package auth

import (
	"net/http/httptest"
	"testing"

	"bizMate/repository"

	"github.com/gofiber/fiber/v2"
)

func TestCheckReauthRequiresProofForCredentials(t *testing.T) {
	hash, err := hashPassword("correct-password")
	if err != nil {
		t.Fatal(err)
	}
	user := repository.User{Provider: repository.PROVIDER_CREDENTIALS, Password: hash}

	app := fiber.New()
	app.Get("/", func(ctx *fiber.Ctx) error {
		if err := checkReauth(ctx, nil, user, "wrong-password"); err == nil {
			t.Error("a wrong password must be rejected")
		}
		if err := checkReauth(ctx, nil, user, "correct-password"); err != nil {
			t.Errorf("the correct password must be accepted, got %v", err)
		}

		// OAuth accounts have no local password: without a second factor there
		// is nothing to re-check.
		oauth := repository.User{Provider: repository.PROVIDER_GOOGLE}
		if err := checkReauth(ctx, nil, oauth, ""); err != nil {
			t.Errorf("an OAuth account without 2FA must pass, got %v", err)
		}
		return ctx.SendStatus(fiber.StatusOK)
	})

	// bcrypt at the production cost takes over a second
	response, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil), 10_000)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != fiber.StatusOK {
		t.Fatalf("got status %d", response.StatusCode)
	}
}
