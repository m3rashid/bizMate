package usertokens

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	emailVerificationPurpose = "email_verification"
	emailVerificationTTL     = 24 * time.Hour
)

var errInvalidEmailVerificationToken = errors.New("invalid email verification token")

var emailVerificationToken = actionToken{purpose: emailVerificationPurpose, ttl: emailVerificationTTL, err: errInvalidEmailVerificationToken}

func GenerateEmailVerification(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return emailVerificationToken.generate(userID, email, passwordHash)
}

func SignEmailVerification(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	return emailVerificationToken.sign(userID, email, passwordHash, expiresAt)
}

func ParseEmailVerification(token string) (*Claims, error) {
	return emailVerificationToken.parse(token)
}
