package utils

import (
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

func WorkspaceIDFromContext(ctx context.Context) uuid.UUID {
	return AuthFromContext(ctx).WorkspaceID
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

// resolveSession validates the token, its session row, the user's token version
// and (when a workspace is given) membership, mirroring getClaims.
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
		go touchUserSession(context.Background(), sessionID)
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

// ExpireTokenCookie is the net/http twin of ExpireTokenCookie.
func ExpireTokenCookieHTTP(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    "",
		Path:     "/",
		Domain:   Ternary(*Env.IsProduction, Env.CookieDomain, "localhost"),
		MaxAge:   -1,
		Expires:  time.Now().Add(-time.Hour),
		HttpOnly: true,
		Secure:   *Env.IsProduction,
		SameSite: http.SameSiteLaxMode,
	})
}

// CheckAuthWithWorkspace is the net/http twin of CheckAuthMiddlewareWithWorkspace.
func CheckAuthWithWorkspace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceID, err := uuid.Parse(r.PathValue("workspaceId"))
		if err != nil || workspaceID == uuid.Nil {
			SendStatus(w, http.StatusUnauthorized)
			return
		}

		token := tokenFromRequest(r)
		state, ok := resolveSession(r.Context(), token, workspaceID)
		if !ok {
			// distinguish "not a member" (keep the cookie) from a dead
			// session (expire it) only on the failure path
			if _, retry := resolveSession(r.Context(), token, uuid.Nil); !retry {
				ExpireTokenCookieHTTP(w)
			}
			SendStatus(w, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), state)))
	})
}

// CheckAuthButAllowUnauthorized is the net/http twin of
// CheckAuthMiddlewareButAllowUnauthorized.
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

// CheckAuthWithoutWorkspace is the net/http twin of
// CheckAuthMiddlewareWithoutWorkspace.
func CheckAuthWithoutWorkspace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state, ok := resolveSession(r.Context(), tokenFromRequest(r), uuid.Nil)
		if !ok {
			ExpireTokenCookieHTTP(w)
			SendStatus(w, http.StatusUnauthorized)
			return
		}
		state.Authorized = true
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), state)))
	})
}
