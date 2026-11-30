package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestCheckCSRFForCookieAuth(t *testing.T) {
	Env.FrontendOrigin = "https://app.example.com"

	app := fiber.New()
	app.Use(CheckCSRFForCookieAuth)
	app.Post("/", func(ctx *fiber.Ctx) error { return ctx.SendStatus(fiber.StatusNoContent) })

	tests := []struct {
		name       string
		cookie     string
		origin     string
		wantStatus int
	}{
		{"cookie from configured origin", "token=jwt", Env.FrontendOrigin, fiber.StatusNoContent},
		{"cookie from foreign origin", "token=jwt", "https://evil.example", fiber.StatusForbidden},
		{"cookie without origin", "token=jwt", "", fiber.StatusForbidden},
		{"bearer client without cookie", "", "", fiber.StatusNoContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(fiber.MethodPost, "/", nil)
			if test.cookie != "" {
				request.Header.Set("Cookie", test.cookie)
			}
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			response, err := app.Test(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != test.wantStatus {
				t.Fatalf("got status %d, want %d", response.StatusCode, test.wantStatus)
			}
		})
	}
}
