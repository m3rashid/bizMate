package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// PermissionObjectType is the object a permission applies to. It aliases the
// domain type, so handlers keep using repository.ObjectType; the constants
// below exist so tygo can emit the string-literal union for the web client.
type PermissionObjectType = repository.ObjectType

const (
	PermissionObjectTypeUser            PermissionObjectType = "user"
	PermissionObjectTypeWorkspace       PermissionObjectType = "workspace"
	PermissionObjectTypeWorkspaceInvite PermissionObjectType = "workspace_invite"
	PermissionObjectTypeForm            PermissionObjectType = "form"
	PermissionObjectTypeFormResponses   PermissionObjectType = "form_responses"
	PermissionObjectTypeFormAnalysis    PermissionObjectType = "form_analysis"
	PermissionObjectTypePermission      PermissionObjectType = "permission"
	PermissionObjectTypeRole            PermissionObjectType = "role"
	PermissionObjectTypeActivity        PermissionObjectType = "activity"
	PermissionObjectTypeCalendarEvent   PermissionObjectType = "calendar_event"
	PermissionObjectTypeTask            PermissionObjectType = "task"
	PermissionObjectTypeProject         PermissionObjectType = "project"
	PermissionObjectTypeWorkflow        PermissionObjectType = "workflow"
	PermissionObjectTypeAgent           PermissionObjectType = "agent"
)

// PermissionLevel is a permission bitmask: one entry can hold several single
// levels OR-ed together, so the constants are the single bits, not every
// combination. It aliases the domain type like PermissionObjectType.
type PermissionLevel = repository.PermissionLevel

const (
	PermissionLevelNone   PermissionLevel = 1
	PermissionLevelRead   PermissionLevel = 2
	PermissionLevelCreate PermissionLevel = 4
	PermissionLevelUpdate PermissionLevel = 8
	PermissionLevelDelete PermissionLevel = 16
	PermissionLevelExport PermissionLevel = 32
	PermissionLevelAdmin  PermissionLevel = 64
)

// RolePermission is one permission entry: a level on an object type, scoped to
// an object (nil uuid means workspace-wide) and optionally granted to a user.
type RolePermission struct {
	ObjectType PermissionObjectType `json:"object_type"`
	ObjectID   uuid.UUID            `json:"object_id"`
	UserID     uuid.UUID            `json:"user_id"`
	Level      PermissionLevel      `json:"level"`
}

func RolePermissionFromModel(permission repository.SingleRolePermission) RolePermission {
	return RolePermission{
		ObjectType: permission.ObjectType,
		ObjectID:   permission.ObjectID,
		UserID:     permission.UserID,
		Level:      permission.Level,
	}
}

// RolePermissionsFromModels keeps a nil list nil so the JSON payload is
// unchanged (null stays null, a list stays a list).
func RolePermissionsFromModels(permissions repository.RolePermissions) []RolePermission {
	if permissions == nil {
		return nil
	}
	out := make([]RolePermission, 0, len(permissions))
	for _, permission := range permissions {
		out = append(out, RolePermissionFromModel(permission))
	}
	return out
}

// Role is one workspace role plus display-only translated labels. Name and
// Description are what default-role matching and the role editor use, so a
// locale must never replace them.
type Role struct {
	ID                 uuid.UUID        `json:"id"`
	Name               string           `json:"name"`
	Description        *string          `json:"description"`
	Permissions        []RolePermission `json:"permissions"`
	WorkspaceID        uuid.UUID        `json:"workspace_id"`
	CreatedAt          time.Time        `json:"created_at"`
	CreatedByID        uuid.UUID        `json:"created_by_id"`
	DisplayName        string           `json:"display_name"`
	DisplayDescription *string          `json:"display_description,omitempty"`
}

func RoleFromModel(role repository.Role, displayName string, displayDescription *string) Role {
	return Role{
		ID:                 role.ID,
		Name:               role.Name,
		Description:        role.Description,
		Permissions:        RolePermissionsFromModels(role.Permissions),
		WorkspaceID:        role.WorkspaceID,
		CreatedAt:          role.CreatedAt.Time,
		CreatedByID:        role.CreatedByID,
		DisplayName:        displayName,
		DisplayDescription: displayDescription,
	}
}

// BarePermission is one direct permission grant on a user, outside any role.
type BarePermission struct {
	ID          uuid.UUID            `json:"id"`
	ObjectType  PermissionObjectType `json:"object_type"`
	ObjectID    uuid.UUID            `json:"object_id"`
	UserID      uuid.UUID            `json:"user_id"`
	WorkspaceID uuid.UUID            `json:"workspace_id"`
	Level       PermissionLevel      `json:"level"`
}

func BarePermissionFromModel(permission repository.BarePermission) BarePermission {
	return BarePermission{
		ID:          permission.ID,
		ObjectType:  permission.ObjectType,
		ObjectID:    permission.ObjectID,
		UserID:      permission.UserID,
		WorkspaceID: permission.WorkspaceID,
		Level:       permission.Level,
	}
}

func BarePermissionsFromModels(permissions []repository.BarePermission) []BarePermission {
	out := make([]BarePermission, 0, len(permissions))
	for _, permission := range permissions {
		out = append(out, BarePermissionFromModel(permission))
	}
	return out
}

// CreateRoleReqBody is the request to create a workspace role.
type CreateRoleReqBody struct {
	Name        string                     `json:"name" validate:"required"`
	Description string                     `json:"description"`
	WorkspaceId uuid.UUID                  `json:"workspaceId" validate:"required"`
	Permissions repository.RolePermissions `json:"permissions" validate:"required"`
}

// UpdateRoleReqBody is the request to update a workspace role.
type UpdateRoleReqBody struct {
	RoleId      uuid.UUID                  `json:"roleId" validate:"required"`
	Name        string                     `json:"name" validate:"required"`
	Description string                     `json:"description"`
	WorkspaceId uuid.UUID                  `json:"workspaceId" validate:"required"`
	Permissions repository.RolePermissions `json:"permissions" validate:"required"`
}

// AddRemoveUserToRoleReqBody assigns or unassigns a user on a role.
type AddRemoveUserToRoleReqBody struct {
	UserId uuid.UUID `json:"userId" validate:"required"`
	RoleId uuid.UUID `json:"roleId" validate:"required"`
}

// DeleteRoleReqBody is the request to delete a role.
type DeleteRoleReqBody struct {
	RoleId uuid.UUID `json:"roleId" validate:"required"`
}

// AddBarePermissionReqBody grants one direct permission to a user.
type AddBarePermissionReqBody struct {
	ObjectType repository.ObjectType      `json:"object_type" validate:"required"`
	ObjectId   uuid.UUID                  `json:"object_id"`
	UserId     uuid.UUID                  `json:"user_id" validate:"required"`
	Level      repository.PermissionLevel `json:"level" validate:"required"`
}
