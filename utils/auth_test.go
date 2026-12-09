package utils

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bizMate/repository"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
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

// stubTokenVersion replaces the database lookup so the middleware can be tested
// without Postgres; tests bump *version to simulate a password change.
func stubTokenVersion(t *testing.T, version *int64) {
	t.Helper()
	original := fetchUserTokenVersion
	fetchUserTokenVersion = func(context.Context, uuid.UUID) (int64, error) { return *version, nil }
	t.Cleanup(func() { fetchUserTokenVersion = original })
}

// stubSession replaces the database lookup so the middleware can be tested
// without Postgres; tests set *revoked to simulate "revoke this device".
func stubSession(t *testing.T, userID uuid.UUID, revoked *bool) {
	t.Helper()
	original := fetchUserSession
	fetchUserSession = func(_ context.Context, sessionID uuid.UUID) (repository.UserSession, error) {
		return repository.UserSession{ID: sessionID, UserID: userID, Revoked: *revoked}, nil
	}
	t.Cleanup(func() { fetchUserSession = original })
}

func TestShouldTouchSession(t *testing.T) {
	now := time.Now()
	if shouldTouchSession(time.Time{}, now) {
		t.Fatal("a session without a last-seen time must not be touched")
	}
	if shouldTouchSession(now.Add(-time.Minute), now) {
		t.Fatal("a recently used session must not be touched again")
	}
	if !shouldTouchSession(now.Add(-10*time.Minute), now) {
		t.Fatal("a session idle for longer than the interval must be touched")
	}
}

func TestInvalidSessionExpiresTokenCookie(t *testing.T) {
	setAuthTestEnv()
	currentVersion := int64(0)
	stubTokenVersion(t, &currentVersion)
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

	userID := uuid.New()
	revoked := false
	stubSession(t, userID, &revoked)
	token, err := GenerateJWT(userID, "x@example.com", "", currentVersion, uuid.New())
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

func TestSessionTokenDiesWhenTokenVersionIsBumped(t *testing.T) {
	setAuthTestEnv()
	currentVersion := int64(0)
	stubTokenVersion(t, &currentVersion)
	app := authTestApp()
	userID := uuid.New()
	revoked := false
	stubSession(t, userID, &revoked)

	status := func(token string) int {
		t.Helper()
		req := httptest.NewRequest(fiber.MethodGet, "/user", nil)
		req.Header.Set("Cookie", "token=Bearer "+token)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}

	stolen, err := GenerateJWT(userID, "x@example.com", "", currentVersion, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if got := status(stolen); got != fiber.StatusOK {
		t.Fatalf("token minted with the current version: got %d, want 200", got)
	}

	// a token from before this change has no version claim at all
	legacy, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId": userID.String(),
		"exp":    time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(Env.SessionSecret))
	if err != nil {
		t.Fatal(err)
	}
	if got := status(legacy); got != fiber.StatusUnauthorized {
		t.Fatalf("legacy token without a session claim must be rejected: got %d, want 401", got)
	}

	// a password reset bumps users.token_version; tokens without the claim
	// decode as version 0, so pre-existing sessions die here too
	currentVersion++
	for name, token := range map[string]string{"versioned": stolen, "legacy": legacy} {
		if got := status(token); got != fiber.StatusUnauthorized {
			t.Fatalf("%s token from before the password change: got %d, want 401", name, got)
		}
	}

	fresh, err := GenerateJWT(userID, "x@example.com", "", currentVersion, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if got := status(fresh); got != fiber.StatusOK {
		t.Fatalf("token minted after the password change: got %d, want 200", got)
	}

	// revoking the device row kills the token even with a current version
	revoked = true
	if got := status(fresh); got != fiber.StatusUnauthorized {
		t.Fatalf("token of a revoked session: got %d, want 401", got)
	}
}
