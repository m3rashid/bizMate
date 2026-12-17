package auth

import (
	"errors"
	"net/url"
	"time"

	"bizMate/internal/platform/env"

	"github.com/google/uuid"
)

const (
	passwordResetTokenPurpose = "password_reset"
	passwordResetTokenTTL     = 30 * time.Minute
)

var errInvalidPasswordResetToken = errors.New("invalid password reset token")

var passwordResetToken = userActionToken{purpose: passwordResetTokenPurpose, ttl: passwordResetTokenTTL, err: errInvalidPasswordResetToken}

func passwordResetFingerprint(email string, passwordHash string) string {
	return userActionFingerprint(email, passwordHash)
}

func generatePasswordResetToken(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return passwordResetToken.generate(userID, email, passwordHash)
}

func SignPasswordResetToken(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	return passwordResetToken.sign(userID, email, passwordHash, expiresAt)
}

func parsePasswordResetToken(token string) (*userActionTokenClaims, error) {
	return passwordResetToken.parse(token)
}

func passwordResetLink(token string) string {
	return env.Env.FrontendUrl + "/auth/reset-password?token=" + url.QueryEscape(token)
}
