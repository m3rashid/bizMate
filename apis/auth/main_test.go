package auth

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/utils"
)

var testMux *http.ServeMux

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m, func(env *harness.Env) {
		testMux = http.NewServeMux()
		SetupHTTP("/api/auth", testMux)
	}))
}

// doRequest serves one request through the migrated auth mux and decodes the
// response the way harness.Env.Do does, so handler tests keep their assertions.
func doRequest(t *testing.T, token, method, path string, body any) harness.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)

	raw := rec.Body.Bytes()
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return harness.Response{Status: rec.Code, Headers: rec.Header(), Body: parsed, Raw: raw}
}

func doAs(t *testing.T, member harness.Member, method, path string, body any) harness.Response {
	t.Helper()
	return doRequest(t, member.Token, method, path, body)
}

func TestLogoutIsPostAndRejectsForeignOrigin(t *testing.T) {
	prevEnv := utils.Env
	t.Cleanup(func() { utils.Env = prevEnv })
	isProduction := false
	utils.Env = utils.Environment{
		IsProduction:   &isProduction,
		FrontendOrigin: "https://app.example.com",
	}

	mux := http.NewServeMux()
	SetupHTTP("/api/auth", mux)

	// GET is exempt from the origin check, so logout must not stay a GET:
	// any site could otherwise log the user out with an <img> tag.
	_, postPattern := mux.Handler(httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if postPattern != "POST /api/auth/logout" {
		t.Fatalf("POST /api/auth/logout resolves to %q, want the logout route", postPattern)
	}
	_, getPattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/api/auth/logout", nil))
	if getPattern == "GET /api/auth/logout" {
		t.Fatal("logout must not be registered as a GET")
	}

	handler := utils.CSRF("https://app.example.com")(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.Header.Set("Cookie", "token=jwt")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign-origin POST /auth/logout: got status %d, want %d", rec.Code, http.StatusForbidden)
	}
	if cookie := rec.Header().Get("Set-Cookie"); cookie != "" {
		t.Fatalf("rejected logout must not clear the session cookie, got %q", cookie)
	}
}
