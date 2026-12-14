package invites

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	TokenPurpose = "workspace_invite"
	TokenIssuer  = "bizmate"
	tokenTTL     = 7 * 24 * time.Hour
)

var ErrInvalidToken = errors.New("invalid workspace invite token")

type TokenClaims struct {
	Purpose     string    `json:"purpose"`
	InviteID    uuid.UUID `json:"inviteId"`
	WorkspaceID uuid.UUID `json:"workspaceId"`
	Email       string    `json:"email"`
	jwt.RegisteredClaims
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func GenerateToken(inviteID, workspaceID uuid.UUID, email string) (string, error) {
	return SignToken(inviteID, workspaceID, email, time.Now().Add(tokenTTL))
}

func SignToken(inviteID, workspaceID uuid.UUID, email string, expiresAt time.Time) (string, error) {
	claims := TokenClaims{
		Purpose:     TokenPurpose,
		InviteID:    inviteID,
		WorkspaceID: workspaceID,
		Email:       NormalizeEmail(email),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			Subject:   inviteID.String(),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(utils.Env.SessionSecret))
}

func ParseToken(token string) (*TokenClaims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&TokenClaims{},
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, ErrInvalidToken
			}
			return []byte(utils.Env.SessionSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(TokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := parsed.Claims.(*TokenClaims)
	if !ok ||
		claims.Purpose != TokenPurpose ||
		claims.InviteID == uuid.Nil ||
		claims.WorkspaceID == uuid.Nil ||
		NormalizeEmail(claims.Email) == "" {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// VerifyToken binds the token from the invitation email to the exact invite
// being accepted, so a matching email string alone grants nothing.
func VerifyToken(token string, invite repository.WorkspaceInvite) error {
	claims, err := ParseToken(token)
	if err != nil {
		return err
	}

	if claims.InviteID != invite.ID ||
		claims.WorkspaceID != invite.WorkspaceID ||
		!strings.EqualFold(claims.Email, invite.Email) {
		return ErrInvalidToken
	}

	return nil
}

func Link(token string) string {
	return utils.Env.FrontendUrl + "/app?inviteToken=" + url.QueryEscape(token)
}
