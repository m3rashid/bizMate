package auth

import (
	"net/http"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/shared"
)

// startSession records a revocable session row and signed cookie; every login path uses it so tokens can be revoked.
func startSession(w http.ResponseWriter, r *http.Request, queries *repository.Queries, user repository.User) error {
	sessionId, err := shared.GenerateUuidV7()
	if err != nil {
		return err
	}

	if err := queries.CreateUserSession(r.Context(), repository.CreateUserSessionParams{
		ID:        sessionId,
		UserID:    user.ID,
		UserAgent: r.Header.Get("User-Agent"),
		Ip:        httpx.ClientIP(r),
	}); err != nil {
		return err
	}

	token, err := authn.GenerateJWT(user.ID, user.Email, user.Avatar, user.TokenVersion, sessionId)
	if err != nil {
		return err
	}

	setTokenCookie(w, token)
	return nil
}
