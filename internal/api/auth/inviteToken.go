package auth

import (
	"bizMate/internal/data/repository"
	"bizMate/internal/services/invites"
)

// The token logic lives in services/invites so agent tools can share it.

func verifyWorkspaceInviteToken(token string, invite repository.WorkspaceInvite) error {
	return invites.VerifyToken(token, invite)
}
