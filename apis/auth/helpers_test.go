package auth

import (
	"bizMate/repository"
	"bizMate/utils"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// The API must never serialize the user model: only the public fields may
// reach a client, no matter what the model grows later.
func TestPartialUserExposesOnlyPublicFields(t *testing.T) {
	encoded, err := json.Marshal(toPartialUser(repository.User{
		ID:               uuid.Must(uuid.NewV7()),
		Name:             "Test",
		Email:            "test@example.com",
		Avatar:           "a",
		Password:         "bcrypt-hash",
		RefreshToken:     "refresh",
		TwoFactorSecret:  ptr("totp-secret"),
		TwoFactorEnabled: true,
		TokenVersion:     3,
	}))
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"id": true, "name": true, "email": true, "avatar": true, "createdAt": true}
	if len(decoded) != len(want) {
		t.Fatalf("partial user exposes %v, want exactly %v", decoded, want)
	}
	for key := range want {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("partial user is missing %q: %v", key, decoded)
		}
	}
}

func ptr[T any](value T) *T {
	return &value
}

func TestRemoveCookieExpiresTheExactCookieSetTokenCookieCreated(t *testing.T) {
	for _, production := range []bool{false, true} {
		name := "development"
		domain := "domain=localhost"
		if production {
			name = "production"
			domain = "domain=.example.com"
		}
		t.Run(name, func(t *testing.T) {
			isProduction := production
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
			setCookieLower := strings.ToLower(setCookie)
			delCookieLower := strings.ToLower(delCookie)

			for _, attr := range []string{domain, "path=/", "samesite=lax"} {
				if !strings.Contains(setCookieLower, attr) {
					t.Fatalf("set cookie %q missing %q", setCookie, attr)
				}
				if !strings.Contains(delCookieLower, attr) {
					t.Fatalf("deletion cookie %q missing %q — browsers would keep the login cookie", delCookie, attr)
				}
			}
			if !strings.Contains(setCookieLower, "max-age=86400") {
				t.Fatalf("set cookie %q missing max-age=86400", setCookie)
			}
			if !strings.Contains(delCookieLower, "samesite=lax") {
				t.Fatalf("deletion cookie %q must use matching SameSite", delCookie)
			}

			// clients honor either an expires in the past or max-age=0
			if strings.Contains(delCookieLower, "expires=") {
				expiresAt := strings.TrimSpace(strings.SplitN(strings.Split(delCookie, "expires=")[1], ";", 2)[0])
				parsed, err := time.Parse(time.RFC1123, expiresAt)
				if err != nil {
					t.Fatalf("deletion cookie %q has unparsable expires %q: %v", delCookie, expiresAt, err)
				}
				if !parsed.Before(time.Now()) {
					t.Fatalf("deletion expires %q is not in the past", expiresAt)
				}
			} else if !strings.Contains(delCookieLower, "max-age=0") {
				t.Fatalf("deletion cookie must expire immediately: %q", delCookie)
			}
		})
	}
}
