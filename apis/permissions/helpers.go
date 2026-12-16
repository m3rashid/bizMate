package permissions

import (
	"context"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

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

// CanGrantPermissions delegates to the shared, fiber-free implementation.
func CanGrantPermissions(held, requested repository.RolePermissions) bool {
	return permissionservice.CanGrantPermissions(held, requested)
}

// requireCanGrant fetches the caller's own permissions and refuses the request
// unless every requested permission is within what they already hold.
func requireCanGrant(ctx context.Context, callerId uuid.UUID, workspaceId uuid.UUID, requested repository.RolePermissions) error {
	held, err := getUserPermissionsHelper(ctx, callerId, workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if !CanGrantPermissions(held, requested) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(ctx, "You can only grant permissions you hold yourself"))
	}
	return nil
}

// requireCanChangeRole is the same rule for editing or deleting an existing
// role: the caller must hold what the role currently grants.
func requireCanChangeRole(ctx context.Context, callerId uuid.UUID, workspaceId uuid.UUID, roleId uuid.UUID) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	role, err := repository.New(pgConn).GetRoleById(ctx, repository.GetRoleByIdParams{ID: roleId, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound)
	}
	return requireCanGrant(ctx, callerId, workspaceId, role.Permissions)
}

// localizeDefaultRole adds translated display labels for the stored default
// member role. User-created role names are workspace content and stay as authored.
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
