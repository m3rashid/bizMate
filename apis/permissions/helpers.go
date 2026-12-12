package permissions

import (
	"bizMate/i18n"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const delete_role = "delete_role"
const create_role = "create_role"
const update_role = "update_role"
const add_user_to_role = "add_user_to_role"
const remove_user_from_role = "remove_user_from_role"
const add_bare_permission_to_user = "add_bare_permission_to_user"
const remove_bare_permission_from_user = "remove_bare_permission_from_user"

type createRoleReqBody struct {
	Name        string                     `json:"name" validate:"required"`
	Description string                     `json:"description"`
	WorkspaceId uuid.UUID                  `json:"workspaceId" validate:"required"`
	Permissions repository.RolePermissions `json:"permissions" validate:"required"`
}

type updateRoleReqBody struct {
	RoleId      uuid.UUID                  `json:"roleId" validate:"required"`
	Name        string                     `json:"name" validate:"required"`
	Description string                     `json:"description"`
	WorkspaceId uuid.UUID                  `json:"workspaceId" validate:"required"`
	Permissions repository.RolePermissions `json:"permissions" validate:"required"`
}

type addRemoveUserToRoleReqBody struct {
	UserId uuid.UUID `json:"userId" validate:"required"`
	RoleId uuid.UUID `json:"roleId" validate:"required"`
}

type deleteRoleReqBody struct {
	RoleId uuid.UUID `json:"roleId" validate:"required"`
}

type addBarePermissionReqBody struct {
	ObjectType repository.ObjectType      `json:"object_type" validate:"required"`
	ObjectId   uuid.UUID                  `json:"object_id"`
	UserId     uuid.UUID                  `json:"user_id" validate:"required"`
	Level      repository.PermissionLevel `json:"level" validate:"required"`
}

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
func requireCanGrant(ctx *fiber.Ctx, callerId uuid.UUID, workspaceId uuid.UUID, requested repository.RolePermissions) error {
	held, err := getUserPermissionsHelper(ctx.Context(), callerId, workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !CanGrantPermissions(held, requested) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You can only grant permissions you hold yourself"))
	}
	return nil
}

// localizedRole carries the stored role untouched plus display-only labels.
// The stored name is what default-role matching and the role editor use, so a
// locale must never replace it.
type localizedRole struct {
	repository.Role
	DisplayName        string  `json:"display_name"`
	DisplayDescription *string `json:"display_description,omitempty"`
}

// localizeDefaultRole adds translated display labels for the stored default
// member role. User-created role names are workspace content and stay as authored.
func localizeDefaultRole(ctx *fiber.Ctx, role repository.Role) localizedRole {
	localized := localizedRole{Role: role, DisplayName: role.Name}
	for _, name := range []string{"Owner", "Admin", "Member", "Viewer"} {
		if role.Name == name {
			localized.DisplayName = i18n.ToLocalString(ctx, name)
			break
		}
	}
	if role.Description != nil && *role.Description == "Default role for invited workspace members" {
		description := i18n.ToLocalString(ctx, *role.Description)
		localized.DisplayDescription = &description
	}
	return localized
}
