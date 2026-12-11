package auth

import (
	"net/http/httptest"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m, func(env *harness.Env) {
		Setup("/api/auth", env.App)
	}))
}

func TestLogoutIsPostAndRejectsForeignOrigin(t *testing.T) {
	prevEnv := utils.Env
	t.Cleanup(func() { utils.Env = prevEnv })
	isProduction := false
	utils.Env = utils.Environment{
		IsProduction:   &isProduction,
		FrontendOrigin: "https://app.example.com",
	}

	app := fiber.New()
	app.Use(utils.CheckCSRFForCookieAuth)
	Setup("/api/auth", app)

	// GET is exempt from the origin check, so logout must not stay a GET:
	// any site could otherwise log the user out with an <img> tag.
	var logoutRoutes []fiber.Route
	for _, route := range app.GetRoutes() {
		if route.Path == "/api/auth/logout" {
			logoutRoutes = append(logoutRoutes, route)
		}
	}
	if len(logoutRoutes) != 1 || logoutRoutes[0].Method != fiber.MethodPost {
		t.Fatalf("expected exactly one POST /api/auth/logout route, got %+v", logoutRoutes)
	}

	req := httptest.NewRequest(fiber.MethodPost, "/api/auth/logout", nil)
	req.Header.Set("Cookie", "token=jwt")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusForbidden {
		t.Fatalf("foreign-origin POST /auth/logout: got status %d, want %d", resp.StatusCode, fiber.StatusForbidden)
	}
	if cookie := resp.Header.Get("Set-Cookie"); cookie != "" {
		t.Fatalf("rejected logout must not clear the session cookie, got %q", cookie)
	}
}
