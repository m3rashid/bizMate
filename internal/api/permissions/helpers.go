package permissions

import (
	"context"
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

const delete_role = "delete_role"
const create_role = "create_role"
const update_role = "update_role"
const add_user_to_role = "add_user_to_role"
const remove_user_from_role = "remove_user_from_role"
const add_bare_permission_to_user = "add_bare_permission_to_user"
const remove_bare_permission_from_user = "remove_bare_permission_from_user"

func hasObjectScopedPermissions(permissions repository.RolePermissions) bool {
	for _, permission := range permissions {
		if permission.ObjectID != uuid.Nil {
			return true
		}
	}
	return false
}

// requireCanGrant fetches the caller's permissions and refuses unless every requested permission is already held.
func requireCanGrant(ctx context.Context, callerId uuid.UUID, workspaceId uuid.UUID, requested repository.RolePermissions) error {
	held, err := permissionservice.GetUserPermissions(ctx, callerId, workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !permissionservice.CanGrantPermissions(held, requested) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(ctx, "You can only grant permissions you hold yourself"))
	}
	return nil
}

// requireCanChangeRole applies the same rule to editing or deleting a role: the caller must hold what it grants.
func requireCanChangeRole(ctx context.Context, callerId uuid.UUID, workspaceId uuid.UUID, roleId uuid.UUID) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	role, err := repository.New(pgConn).GetRoleById(ctx, repository.GetRoleByIdParams{ID: roleId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	return requireCanGrant(ctx, callerId, workspaceId, role.Permissions)
}

// localizeDefaultRole translates labels for default roles; user-created names are workspace content, kept as authored.
func localizeDefaultRole(ctx context.Context, role repository.Role) contracts.Role {
	displayName := role.Name
	for _, name := range []string{"Owner", "Admin", "Member", "Viewer"} {
		if role.Name == name {
			displayName = i18n.ToLocalStringCtx(ctx, name)
			break
		}
	}
	var displayDescription *string
	if role.Description != nil && *role.Description == "Default role for invited workspace members" {
		description := i18n.ToLocalStringCtx(ctx, *role.Description)
		displayDescription = &description
	}
	return contracts.RoleFromModel(role, displayName, displayDescription)
}
