package auth

import (
	"bizMate/utils"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestRemoveCookieExpiresTheExactCookieSetTokenCookieCreated(t *testing.T) {
	isProduction := false
	utils.Env = utils.Environment{IsProduction: &isProduction, CookieDomain: ".example.com"}

	app := fiber.New()
	app.Get("/set", func(ctx *fiber.Ctx) error {
		setTokenCookie(ctx, "jwt")
		return nil
	})
	app.Get("/del", func(ctx *fiber.Ctx) error {
		removeCookie(ctx)
		return nil
	})

	setResp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/set", nil))
	if err != nil {
		t.Fatal(err)
	}
	delResp, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/del", nil))
	if err != nil {
		t.Fatal(err)
	}

	setCookie := setResp.Header.Get("Set-Cookie")
	delCookie := delResp.Header.Get("Set-Cookie")

	for _, attr := range []string{"domain=localhost", "path=/"} {
		if !strings.Contains(setCookie, attr) {
			t.Fatalf("set cookie %q missing %q", setCookie, attr)
		}
		if !strings.Contains(delCookie, attr) {
			t.Fatalf("deletion cookie %q missing %q — browsers would keep the login cookie", delCookie, attr)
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
}
