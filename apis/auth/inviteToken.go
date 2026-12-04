package auth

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
	workspaceInviteTokenPurpose = "workspace_invite"
	workspaceInviteTokenIssuer  = "bizmate"
	workspaceInviteTokenTTL     = 7 * 24 * time.Hour
)

var errInvalidWorkspaceInviteToken = errors.New("invalid workspace invite token")

type workspaceInviteTokenClaims struct {
	Purpose     string    `json:"purpose"`
	InviteID    uuid.UUID `json:"inviteId"`
	WorkspaceID uuid.UUID `json:"workspaceId"`
	Email       string    `json:"email"`
	jwt.RegisteredClaims
}

func generateWorkspaceInviteToken(inviteID, workspaceID uuid.UUID, email string) (string, error) {
	return signWorkspaceInviteToken(inviteID, workspaceID, email, time.Now().Add(workspaceInviteTokenTTL))
}

func signWorkspaceInviteToken(inviteID, workspaceID uuid.UUID, email string, expiresAt time.Time) (string, error) {
	claims := workspaceInviteTokenClaims{
		Purpose:     workspaceInviteTokenPurpose,
		InviteID:    inviteID,
		WorkspaceID: workspaceID,
		Email:       normalizeEmail(email),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    workspaceInviteTokenIssuer,
			Subject:   inviteID.String(),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(utils.Env.SessionSecret))
}

func parseWorkspaceInviteToken(token string) (*workspaceInviteTokenClaims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&workspaceInviteTokenClaims{},
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, errInvalidWorkspaceInviteToken
			}
			return []byte(utils.Env.SessionSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(workspaceInviteTokenIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, errInvalidWorkspaceInviteToken
	}

	claims, ok := parsed.Claims.(*workspaceInviteTokenClaims)
	if !ok ||
		claims.Purpose != workspaceInviteTokenPurpose ||
		claims.InviteID == uuid.Nil ||
		claims.WorkspaceID == uuid.Nil ||
		normalizeEmail(claims.Email) == "" {
		return nil, errInvalidWorkspaceInviteToken
	}

	return claims, nil
}

// verifyWorkspaceInviteToken binds the token from the invitation email to the
// exact invite being accepted, so a matching email string alone grants nothing.
func verifyWorkspaceInviteToken(token string, invite repository.WorkspaceInvite) error {
	claims, err := parseWorkspaceInviteToken(token)
	if err != nil {
		return err
	}

	if claims.InviteID != invite.ID ||
		claims.WorkspaceID != invite.WorkspaceID ||
		!strings.EqualFold(claims.Email, invite.Email) {
		return errInvalidWorkspaceInviteToken
	}

	return nil
}

func workspaceInviteLink(token string) string {
	return utils.Env.FrontendUrl + "/app?inviteToken=" + url.QueryEscape(token)
}
