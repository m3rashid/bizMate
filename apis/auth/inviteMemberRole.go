package auth

import (
	"context"

	"bizMate/repository"
	"bizMate/services/roles"

	"github.com/google/uuid"
)

// The rules live in services/roles so agent tools can share them; these wrappers keep existing call sites unchanged.

var errInviteRoleNotGrantable = roles.ErrInviteRoleNotGrantable

const (
	defaultMemberRoleName        = roles.DefaultMemberRoleName
	defaultMemberRoleDescription = roles.DefaultMemberRoleDescription
)

type roleQueries = roles.Queries

func DefaultMemberRolePermissions() repository.RolePermissions {
	return roles.DefaultMemberRolePermissions()
}

func assignDefaultMemberRole(ctx context.Context, queries roleQueries, invite repository.WorkspaceInvite, userId uuid.UUID) error {
	return roles.AssignDefaultMemberRole(ctx, queries, invite, userId)
}
