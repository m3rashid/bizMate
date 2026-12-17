package authn

import (
	"bizMate/internal/platform/env"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func setHTTPAuthTestEnv(t *testing.T) {
	t.Helper()
	original := env.Env
	env.Env = env.Environment{
		IsProduction:  false,
		CookieDomain:  ".example.com",
		SessionSecret: "0123456789abcdef0123456789abcdef",
	}
	t.Cleanup(func() { env.Env = original })
}

// stubHTTPSession replaces the DB lookup; failingWorkspace simulates a non-member of the addressed workspace.
func stubHTTPSession(t *testing.T, userID uuid.UUID, revoked *bool, version *int64, failingWorkspace bool) {
	t.Helper()
	original := fetchSession
	fetchSession = func(_ context.Context, sessionID uuid.UUID, workspaceID uuid.UUID) (sessionSnapshot, error) {
		if failingWorkspace && workspaceID != uuid.Nil {
			return sessionSnapshot{}, context.Canceled
		}
		return sessionSnapshot{
			session:      repository.UserSession{ID: sessionID, UserID: userID, Revoked: *revoked},
			tokenVersion: *version,
		}, nil
	}
	t.Cleanup(func() { fetchSession = original })
}

func authHTTPRequest(t *testing.T, workspaceID uuid.UUID, token string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/"+workspaceID.String()+"/thing", nil)
	if token != "" {
		request.AddCookie(&http.Cookie{Name: "token", Value: token})
	}
	return request
}

func signedHTTPToken(t *testing.T, userID uuid.UUID, version int64) string {
	t.Helper()
	token, err := GenerateJWT(userID, "user@example.com", "", version, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

func TestParseTokenToClaimsAcceptsQuotedCookieValue(t *testing.T) {
	setHTTPAuthTestEnv(t)
	userID := uuid.New()
	token, err := GenerateJWT(userID, "user@example.com", "", 0, uuid.New())
	if err != nil {
		t.Fatal(err)
	}

	// Go's cookie serializer quotes values containing spaces; the frontend forwards that quoted value verbatim as Authorization.
	claims, err := parseTokenToClaims(`"Bearer ` + token + `"`)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != userID.String() {
		t.Fatalf("user id = %q, want %q", claims.UserID, userID.String())
	}
}

func TestCheckAuthWithWorkspaceHTTP(t *testing.T) {
	setHTTPAuthTestEnv(t)
	userID := uuid.New()
	workspaceID := uuid.New()
	revoked := false
	version := int64(2)
	stubHTTPSession(t, userID, &revoked, &version, false)

	mux := http.NewServeMux()
	mux.Handle("GET /api/{workspaceId}/thing", CheckAuthWithWorkspace(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state := AuthFromContext(r.Context())
		if state.UserID != userID || state.WorkspaceID != workspaceID || state.Email != "user@example.com" {
			t.Errorf("unexpected auth state: %+v", state)
		}
		if got, _ := UserAndWorkspaceIDsFromContext(r.Context()); got != userID {
			t.Errorf("user id from context = %s, want %s", got, userID)
		}
		w.WriteHeader(http.StatusOK)
	})))

	t.Run("valid token passes", func(t *testing.T) {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, authHTTPRequest(t, workspaceID, signedHTTPToken(t, userID, version)))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
	})

	t.Run("missing token is rejected", func(t *testing.T) {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, authHTTPRequest(t, workspaceID, ""))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
	})

	t.Run("revoked session is rejected and the cookie expires", func(t *testing.T) {
		revoked := true
		version := int64(2)
		stubHTTPSession(t, userID, &revoked, &version, false)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, authHTTPRequest(t, workspaceID, signedHTTPToken(t, userID, version)))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
		if cookie := response.Header().Get("Set-Cookie"); cookie == "" {
			t.Fatal("a dead session must expire the token cookie")
		}
	})

	t.Run("non member keeps the cookie", func(t *testing.T) {
		revoked := false
		version := int64(2)
		stubHTTPSession(t, userID, &revoked, &version, true)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, authHTTPRequest(t, workspaceID, signedHTTPToken(t, userID, version)))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
		if cookie := response.Header().Get("Set-Cookie"); cookie != "" {
			t.Fatalf("a non member must keep the cookie, got %q", cookie)
		}
	})
}

func TestCheckAuthButAllowUnauthorizedHTTP(t *testing.T) {
	setHTTPAuthTestEnv(t)
	mux := http.NewServeMux()
	mux.Handle("POST /api/{workspaceId}/thing", CheckAuthButAllowUnauthorized(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if AuthFromContext(r.Context()).UserID != uuid.Nil {
			t.Error("anonymous request must not carry an auth state")
		}
		w.WriteHeader(http.StatusNoContent)
	})))

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/"+uuid.New().String()+"/thing", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}

func TestCheckAuthWithoutWorkspaceHTTP(t *testing.T) {
	setHTTPAuthTestEnv(t)
	userID := uuid.New()
	revoked := false
	version := int64(1)
	stubHTTPSession(t, userID, &revoked, &version, false)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := CheckAuthWithoutWorkspace(next)

	t.Run("missing token expires the cookie", func(t *testing.T) {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/account", nil))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", response.Code)
		}
		if cookie := response.Header().Get("Set-Cookie"); cookie == "" {
			t.Fatal("expected the token cookie to expire")
		}
	})

	t.Run("valid token passes", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/account", nil)
		request.AddCookie(&http.Cookie{Name: "token", Value: signedHTTPToken(t, userID, version)})
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", response.Code)
		}
	})
}
