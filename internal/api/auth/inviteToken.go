package auth

import (
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/invites"

	"github.com/google/uuid"
)

// The token logic lives in services/invites so agent tools can share it; wrappers keep existing call sites unchanged.

func SignWorkspaceInviteToken(inviteID, workspaceID uuid.UUID, email string, expiresAt time.Time) (string, error) {
	return invites.SignToken(inviteID, workspaceID, email, expiresAt)
}

func verifyWorkspaceInviteToken(token string, invite repository.WorkspaceInvite) error {
	return invites.VerifyToken(token, invite)
}
