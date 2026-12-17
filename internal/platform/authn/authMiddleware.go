package authn

import (
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/shared"
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// AuthState is what the auth middleware resolved for one request.
type AuthState struct {
	Email        string
	UserID       uuid.UUID
	WorkspaceID  uuid.UUID
	SessionID    uuid.UUID
	TokenVersion int64
	Authorized   bool
}

type contextKey string

const authContextKey contextKey = "auth"

func WithAuth(ctx context.Context, state AuthState) context.Context {
	return context.WithValue(ctx, authContextKey, state)
}

func AuthFromContext(ctx context.Context) AuthState {
	state, _ := ctx.Value(authContextKey).(AuthState)
	return state
}

func UserIDFromContext(ctx context.Context) uuid.UUID {
	return AuthFromContext(ctx).UserID
}

func UserAndWorkspaceIDsFromContext(ctx context.Context) (uuid.UUID, uuid.UUID) {
	state := AuthFromContext(ctx)
	return state.UserID, state.WorkspaceID
}

func UserEmailFromContext(ctx context.Context) string {
	return AuthFromContext(ctx).Email
}

func TokenVersionFromContext(ctx context.Context) int64 {
	return AuthFromContext(ctx).TokenVersion
}

func SessionIDFromContext(ctx context.Context) uuid.UUID {
	return AuthFromContext(ctx).SessionID
}

// resolveSession validates the token, session row, token version and (with a workspace) membership.
func resolveSession(ctx context.Context, token string, workspaceID uuid.UUID) (AuthState, bool) {
	claims, err := parseTokenToClaims(token)
	if err != nil {
		return AuthState{}, false
	}
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil || sessionID == uuid.Nil {
		return AuthState{}, false
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil || userID == uuid.Nil {
		return AuthState{}, false
	}

	snapshot, err := fetchSession(ctx, sessionID, workspaceID)
	if err != nil || snapshot.session.Revoked || snapshot.session.UserID != userID || snapshot.tokenVersion != claims.TokenVersion {
		return AuthState{}, false
	}

	// keep the device list's "last seen" honest without a write per request
	if snapshot.session.LastSeenAt.Valid && shouldTouchSession(snapshot.session.LastSeenAt.Time, time.Now()) {
		go touchUserSession(context.Background(), httpx.QueriesFromContext(ctx), sessionID)
	}

	return AuthState{
		Email:        claims.Email,
		UserID:       userID,
		WorkspaceID:  workspaceID,
		SessionID:    sessionID,
		TokenVersion: snapshot.tokenVersion,
		Authorized:   true,
	}, true
}

func tokenFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie("token"); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	return r.Header.Get("Authorization")
}

func ExpireTokenCookieHTTP(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    "",
		Path:     "/",
		Domain:   shared.Ternary(env.Env.IsProduction, env.Env.CookieDomain, "localhost"),
		MaxAge:   -1,
		Expires:  time.Now().Add(-time.Hour),
		HttpOnly: true,
		Secure:   env.Env.IsProduction,
		SameSite: http.SameSiteLaxMode,
	})
}

func CheckAuthWithWorkspace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceID, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil || workspaceID == uuid.Nil {
			httpx.SendStatus(w, http.StatusUnauthorized)
			return
		}

		token := tokenFromRequest(r)
		state, ok := resolveSession(r.Context(), token, workspaceID)
		if !ok {
			// distinguish "not a member" (keep the cookie) from a dead session (expire it) only on the failure path
			if _, retry := resolveSession(r.Context(), token, uuid.Nil); !retry {
				ExpireTokenCookieHTTP(w)
			}
			httpx.SendStatus(w, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), state)))
	})
}

func CheckAuthButAllowUnauthorized(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state, ok := resolveSession(r.Context(), tokenFromRequest(r), uuid.Nil)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		workspaceID, _ := uuid.Parse(r.PathValue("workspaceId"))
		state.WorkspaceID = workspaceID
		state.Authorized = workspaceID != uuid.Nil
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), state)))
	})
}

func CheckAuthWithoutWorkspace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state, ok := resolveSession(r.Context(), tokenFromRequest(r), uuid.Nil)
		if !ok {
			ExpireTokenCookieHTTP(w)
			httpx.SendStatus(w, http.StatusUnauthorized)
			return
		}
		state.Authorized = true
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), state)))
	})
}
