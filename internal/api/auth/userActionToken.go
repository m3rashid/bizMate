package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// userActionToken is the shared JWT format for emailed action links (password reset, email verification):
// one purpose claim, one fingerprint binding the link to the stored email + password hash, one lifetime.
type userActionToken struct {
	purpose string
	ttl     time.Duration
	err     error
}

const userActionTokenIssuer = "bizmate"

type userActionTokenClaims struct {
	Purpose     string `json:"purpose"`
	Fingerprint string `json:"fingerprint"`
	jwt.RegisteredClaims
}

// userActionFingerprint makes the link single-use: it dies when the email or password changes.
func userActionFingerprint(email string, passwordHash string) string {
	sum := sha256.Sum256([]byte(normalizeEmail(email) + ":" + passwordHash))
	return hex.EncodeToString(sum[:])
}

func (a userActionToken) generate(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return a.sign(userID, email, passwordHash, time.Now().Add(a.ttl))
}

func (a userActionToken) sign(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	claims := userActionTokenClaims{
		Purpose:     a.purpose,
		Fingerprint: userActionFingerprint(email, passwordHash),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    userActionTokenIssuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(env.Env.SessionSecret))
}

func (a userActionToken) parse(token string) (*userActionTokenClaims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&userActionTokenClaims{},
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, a.err
			}
			return []byte(env.Env.SessionSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(userActionTokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, a.err
	}

	claims, ok := parsed.Claims.(*userActionTokenClaims)
	if !ok || claims.Purpose != a.purpose || claims.Fingerprint == "" {
		return nil, a.err
	}
	if id, err := uuid.Parse(claims.Subject); err != nil || id == uuid.Nil {
		return nil, a.err
	}

	return claims, nil
}

func (claims *userActionTokenClaims) userID() uuid.UUID {
	id, _ := uuid.Parse(claims.Subject)
	return id
}

func (claims *userActionTokenClaims) matchesUser(user repository.User) bool {
	return claims.userID() == user.ID && claims.Fingerprint == userActionFingerprint(user.Email, user.Password)
}
