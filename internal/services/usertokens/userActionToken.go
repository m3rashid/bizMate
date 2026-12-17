package usertokens

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const issuer = "bizmate"

// Claims is the shared JWT payload for emailed action links (password reset, email verification):
// one purpose claim, one fingerprint binding the link to the stored email + password hash.
type Claims struct {
	Purpose     string `json:"purpose"`
	Fingerprint string `json:"fingerprint"`
	jwt.RegisteredClaims
}

// actionToken is one kind of emailed link: its purpose string, lifetime and the error it reports.
type actionToken struct {
	purpose string
	ttl     time.Duration
	err     error
}

// NormalizeEmail lowercases emails (RFC 5321); mixed-case squatting defeated uniqueness and hijacked invites.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// fingerprint makes the link single-use: it dies when the email or password changes.
func fingerprint(email string, passwordHash string) string {
	sum := sha256.Sum256([]byte(NormalizeEmail(email) + ":" + passwordHash))
	return hex.EncodeToString(sum[:])
}

func (a actionToken) generate(userID uuid.UUID, email string, passwordHash string) (string, error) {
	return a.sign(userID, email, passwordHash, time.Now().Add(a.ttl))
}

func (a actionToken) sign(userID uuid.UUID, email string, passwordHash string, expiresAt time.Time) (string, error) {
	claims := Claims{
		Purpose:     a.purpose,
		Fingerprint: fingerprint(email, passwordHash),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(env.Env.SessionSecret))
}

func (a actionToken) parse(token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&Claims{},
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, a.err
			}
			return []byte(env.Env.SessionSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, a.err
	}

	claims, ok := parsed.Claims.(*Claims)
	if !ok || claims.Purpose != a.purpose || claims.Fingerprint == "" {
		return nil, a.err
	}
	if id, err := uuid.Parse(claims.Subject); err != nil || id == uuid.Nil {
		return nil, a.err
	}

	return claims, nil
}

func (c *Claims) UserID() uuid.UUID {
	id, _ := uuid.Parse(c.Subject)
	return id
}

func (c *Claims) MatchesUser(user repository.User) bool {
	return c.UserID() == user.ID && c.Fingerprint == fingerprint(user.Email, user.Password)
}
