package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	passwordResetTokenPurpose = "password_reset"
	passwordResetTokenIssuer  = "bizmate"
	passwordResetTokenTTL     = 30 * time.Minute
)

var errInvalidPasswordResetToken = errors.New("invalid password reset token")

type passwordResetTokenClaims struct {
	Purpose     string `json:"purpose"`
	Fingerprint string `json:"fingerprint"`
	jwt.RegisteredClaims
}

// passwordResetFingerprint binds the link to the exact stored email and
// password hash, making each link single-use and dead after either changes.
func passwordResetFingerprint(email string, passwordHash string) string {
	sum := sha256.Sum256([]byte(normalizeEmail(email) + ":" + passwordHash))
	return hex.EncodeToString(sum[:])
}

func generatePasswordResetToken(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return SignPasswordResetToken(userID, email, passwordHash, time.Now().Add(passwordResetTokenTTL))
}

func SignPasswordResetToken(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	claims := passwordResetTokenClaims{
		Purpose:     passwordResetTokenPurpose,
		Fingerprint: passwordResetFingerprint(email, passwordHash),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    passwordResetTokenIssuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(utils.Env.SessionSecret))
}

func parsePasswordResetToken(token string) (*passwordResetTokenClaims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&passwordResetTokenClaims{},
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, errInvalidPasswordResetToken
			}
			return []byte(utils.Env.SessionSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(passwordResetTokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, errInvalidPasswordResetToken
	}

	claims, ok := parsed.Claims.(*passwordResetTokenClaims)
	if !ok || claims.Purpose != passwordResetTokenPurpose || claims.Fingerprint == "" {
		return nil, errInvalidPasswordResetToken
	}
	if id, err := uuid.Parse(claims.Subject); err != nil || id == uuid.Nil {
		return nil, errInvalidPasswordResetToken
	}

	return claims, nil
}

func (claims *passwordResetTokenClaims) userID() uuid.UUID {
	id, _ := uuid.Parse(claims.Subject)
	return id
}

func (claims *passwordResetTokenClaims) matchesUser(user repository.User) bool {
	return claims.userID() == user.ID && claims.Fingerprint == passwordResetFingerprint(user.Email, user.Password)
}

func passwordResetLink(token string) string {
	return utils.Env.FrontendUrl + "/auth/reset-password?token=" + url.QueryEscape(token)
}
