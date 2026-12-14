package auth

import (
	"time"

	"bizMate/repository"
	"bizMate/services/invites"

	"github.com/google/uuid"
)

// The token logic lives in services/invites so the agent tools can use it too;
// these wrappers keep the existing call sites and tests unchanged.

type workspaceInviteTokenClaims = invites.TokenClaims

var errInvalidWorkspaceInviteToken = invites.ErrInvalidToken

const workspaceInviteTokenPurpose = invites.TokenPurpose
const workspaceInviteTokenIssuer = invites.TokenIssuer

func generateWorkspaceInviteToken(inviteID, workspaceID uuid.UUID, email string) (string, error) {
	return invites.GenerateToken(inviteID, workspaceID, email)
}

func SignWorkspaceInviteToken(inviteID, workspaceID uuid.UUID, email string, expiresAt time.Time) (string, error) {
	return invites.SignToken(inviteID, workspaceID, email, expiresAt)
}

func parseWorkspaceInviteToken(token string) (*workspaceInviteTokenClaims, error) {
	return invites.ParseToken(token)
}

func verifyWorkspaceInviteToken(token string, invite repository.WorkspaceInvite) error {
	return invites.VerifyToken(token, invite)
}

func workspaceInviteLink(token string) string {
	return invites.Link(token)
}
