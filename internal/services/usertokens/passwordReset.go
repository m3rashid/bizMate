package usertokens

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	passwordResetPurpose = "password_reset"
	passwordResetTTL     = 30 * time.Minute
)

var errInvalidPasswordResetToken = errors.New("invalid password reset token")

var passwordResetToken = actionToken{purpose: passwordResetPurpose, ttl: passwordResetTTL, err: errInvalidPasswordResetToken}

func GeneratePasswordReset(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return passwordResetToken.generate(userID, email, passwordHash)
}

func SignPasswordReset(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	return passwordResetToken.sign(userID, email, passwordHash, expiresAt)
}

func ParsePasswordReset(token string) (*Claims, error) {
	return passwordResetToken.parse(token)
}
