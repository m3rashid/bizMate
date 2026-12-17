package auth

import (
	"errors"
	"net/url"
	"time"

	"bizMate/internal/platform/env"

	"github.com/google/uuid"
)

const (
	emailVerificationTokenPurpose = "email_verification"
	emailVerificationTokenTTL     = 24 * time.Hour
)

var errInvalidEmailVerificationToken = errors.New("invalid email verification token")

var emailVerificationToken = userActionToken{purpose: emailVerificationTokenPurpose, ttl: emailVerificationTokenTTL, err: errInvalidEmailVerificationToken}

func emailVerificationFingerprint(email string, passwordHash string) string {
	return userActionFingerprint(email, passwordHash)
}

func generateEmailVerificationToken(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return emailVerificationToken.generate(userID, email, passwordHash)
}

func SignEmailVerificationToken(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	return emailVerificationToken.sign(userID, email, passwordHash, expiresAt)
}

func parseEmailVerificationToken(token string) (*userActionTokenClaims, error) {
	return emailVerificationToken.parse(token)
}

func emailVerificationLink(token string) string {
	return env.Env.FrontendUrl + "/auth/verify-email?token=" + url.QueryEscape(token)
}
