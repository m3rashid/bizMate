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
	emailVerificationTokenPurpose = "email_verification"
	emailVerificationTokenIssuer  = "bizmate"
	emailVerificationTokenTTL     = 24 * time.Hour
)

var errInvalidEmailVerificationToken = errors.New("invalid email verification token")

type emailVerificationTokenClaims struct {
	Purpose     string `json:"purpose"`
	Fingerprint string `json:"fingerprint"`
	jwt.RegisteredClaims
}

// emailVerificationFingerprint binds the link to the stored password hash, so
// it dies if the account's password changes. Reuse is stopped by
// MarkUserEmailVerified only updating a still-unverified row.
func emailVerificationFingerprint(passwordHash string) string {
	sum := sha256.Sum256([]byte(passwordHash))
	return hex.EncodeToString(sum[:])
}

func generateEmailVerificationToken(userID uuid.UUID, passwordHash string) (string, error) {
	return SignEmailVerificationToken(userID, passwordHash, time.Now().Add(emailVerificationTokenTTL))
}

func SignEmailVerificationToken(userID uuid.UUID, passwordHash string, expiresAt time.Time) (string, error) {
	claims := emailVerificationTokenClaims{
		Purpose:     emailVerificationTokenPurpose,
		Fingerprint: emailVerificationFingerprint(passwordHash),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    emailVerificationTokenIssuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(utils.Env.SessionSecret))
}

func parseEmailVerificationToken(token string) (*emailVerificationTokenClaims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&emailVerificationTokenClaims{},
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, errInvalidEmailVerificationToken
			}
			return []byte(utils.Env.SessionSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(emailVerificationTokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, errInvalidEmailVerificationToken
	}

	claims, ok := parsed.Claims.(*emailVerificationTokenClaims)
	if !ok || claims.Purpose != emailVerificationTokenPurpose || claims.Fingerprint == "" {
		return nil, errInvalidEmailVerificationToken
	}
	if id, err := uuid.Parse(claims.Subject); err != nil || id == uuid.Nil {
		return nil, errInvalidEmailVerificationToken
	}

	return claims, nil
}

func (claims *emailVerificationTokenClaims) userID() uuid.UUID {
	id, _ := uuid.Parse(claims.Subject)
	return id
}

func (claims *emailVerificationTokenClaims) matchesUser(user repository.User) bool {
	return claims.userID() == user.ID && claims.Fingerprint == emailVerificationFingerprint(user.Password)
}

func emailVerificationLink(token string) string {
	return utils.Env.FrontendUrl + "/auth/verify-email?token=" + url.QueryEscape(token)
}
