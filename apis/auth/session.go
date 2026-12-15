package auth

import (
	"net/http"

	"bizMate/repository"
	"bizMate/utils"
)

// startSession records a revocable session row and sets the signed cookie that
// names it. Every login path goes through here so every token can be revoked.
func startSession(w http.ResponseWriter, r *http.Request, queries *repository.Queries, user repository.User) error {
	sessionId, err := utils.GenerateUuidV7()
	if err != nil {
		return err
	}

	if err := queries.CreateUserSession(r.Context(), repository.CreateUserSessionParams{
		ID:        sessionId,
		UserID:    user.ID,
		UserAgent: r.Header.Get("User-Agent"),
		Ip:        utils.GetDeviceIPHTTP(r),
	}); err != nil {
		return err
	}

	token, err := utils.GenerateJWT(user.ID, user.Email, user.Avatar, user.TokenVersion, sessionId)
	if err != nil {
		return err
	}

	setTokenCookie(w, token)
	return nil
}
