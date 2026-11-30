package utils

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func authTestApp() *fiber.App {
	app := fiber.New()
	app.Get("/user", CheckAuthMiddlewareWithoutWorkspace, func(ctx *fiber.Ctx) error {
		return ctx.SendStatus(fiber.StatusOK)
	})
	return app
}

func setAuthTestEnv() {
	isProduction := false
	Env = Environment{
		IsProduction:  &isProduction,
		CookieDomain:  ".example.com",
		SessionSecret: "0123456789abcdef0123456789abcdef",
	}
}

func TestInvalidSessionExpiresTokenCookie(t *testing.T) {
	setAuthTestEnv()
	app := authTestApp()

	resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/user", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("no cookie: got %d, want 401", resp.StatusCode)
	}

	req := httptest.NewRequest(fiber.MethodGet, "/user", nil)
	req.Header.Set("Cookie", "token=Bearer not.a.real.jwt")
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusUnauthorized {
		t.Fatalf("garbage token: got %d, want 401", resp.StatusCode)
	}
	delCookie := resp.Header.Get("Set-Cookie")
	for _, attr := range []string{"domain=localhost", "path=/"} {
		if !strings.Contains(delCookie, attr) {
			t.Fatalf("401 for a rejected session must expire the cookie: %q missing %q", delCookie, attr)
		}
	}
	expiresAt := strings.TrimSpace(strings.SplitN(strings.Split(delCookie, "expires=")[1], ";", 2)[0])
	parsed, err := time.Parse(time.RFC1123, expiresAt)
	if err != nil {
		t.Fatalf("deletion cookie %q has unparsable expires %q: %v", delCookie, expiresAt, err)
	}
	if !parsed.Before(time.Now()) {
		t.Fatalf("deletion expires %q is not in the past", expiresAt)
	}

	token, err := GenerateJWT(uuid.New(), "x@example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(fiber.MethodGet, "/user", nil)
	req.Header.Set("Cookie", "token=Bearer "+token)
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("valid token: got %d, want 200", resp.StatusCode)
	}
	if setCookie := resp.Header.Get("Set-Cookie"); strings.Contains(setCookie, "token") {
		t.Fatalf("valid session must not expire the cookie, got %q", setCookie)
	}
}
