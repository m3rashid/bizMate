package invites

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"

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

func GenerateToken(inviteID, workspaceID uuid.UUID, email string) (string, error) {
	return SignToken(inviteID, workspaceID, email, time.Now().Add(tokenTTL))
}

func SignToken(inviteID, workspaceID uuid.UUID, email string, expiresAt time.Time) (string, error) {
	claims := TokenClaims{
		Purpose:     TokenPurpose,
		InviteID:    inviteID,
		WorkspaceID: workspaceID,
		Email:       shared.NormalizeEmail(email),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			Subject:   inviteID.String(),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	return authn.SignClaims(claims, []byte(env.Env.SessionSecret))
}

func ParseToken(token string) (*TokenClaims, error) {
	claims := &TokenClaims{}
	if err := authn.ParseClaims(token, []byte(env.Env.SessionSecret), claims,
		jwt.WithIssuer(TokenIssuer),
		jwt.WithExpirationRequired(),
	); err != nil {
		return nil, ErrInvalidToken
	}

	if claims.Purpose != TokenPurpose ||
		claims.InviteID == uuid.Nil ||
		claims.WorkspaceID == uuid.Nil ||
		shared.NormalizeEmail(claims.Email) == "" {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// VerifyToken binds the email token to the exact invite accepted, so a matching email string alone grants nothing.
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
	return env.Env.FrontendUrl + "/app?inviteToken=" + url.QueryEscape(token)
}
