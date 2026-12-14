package auth

import (
	"context"

	"bizMate/repository"
	"bizMate/services/roles"

	"github.com/google/uuid"
)

// The rules live in services/roles so the agent tools can use them too; these
// wrappers keep the existing call sites and tests unchanged.

var errInviteRoleNotGrantable = roles.ErrInviteRoleNotGrantable

const (
	defaultMemberRoleName        = roles.DefaultMemberRoleName
	defaultMemberRoleDescription = roles.DefaultMemberRoleDescription
)

type roleQueries = roles.Queries

func DefaultMemberRolePermissions() repository.RolePermissions {
	return roles.DefaultMemberRolePermissions()
}

func ensureMemberRole(ctx context.Context, queries roleQueries, workspaceId, createdById uuid.UUID) (repository.Role, error) {
	return roles.EnsureMemberRole(ctx, queries, workspaceId, createdById)
}

func assignDefaultMemberRole(ctx context.Context, queries roleQueries, invite repository.WorkspaceInvite, userId uuid.UUID) error {
	return roles.AssignDefaultMemberRole(ctx, queries, invite, userId)
}
