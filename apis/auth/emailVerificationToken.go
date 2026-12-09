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

// emailVerificationFingerprint binds the link to the stored email and password
// hash, so it dies if either changes. Reuse is stopped by MarkUserEmailVerified
// only updating a still-unverified row.
func emailVerificationFingerprint(email string, passwordHash string) string {
	sum := sha256.Sum256([]byte(normalizeEmail(email) + ":" + passwordHash))
	return hex.EncodeToString(sum[:])
}

func generateEmailVerificationToken(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return SignEmailVerificationToken(userID, email, passwordHash, time.Now().Add(emailVerificationTokenTTL))
}

func SignEmailVerificationToken(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	claims := emailVerificationTokenClaims{
		Purpose:     emailVerificationTokenPurpose,
		Fingerprint: emailVerificationFingerprint(email, passwordHash),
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
	return claims.userID() == user.ID && claims.Fingerprint == emailVerificationFingerprint(user.Email, user.Password)
}

func emailVerificationLink(token string) string {
	return utils.Env.FrontendUrl + "/auth/verify-email?token=" + url.QueryEscape(token)
}
