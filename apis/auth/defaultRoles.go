package auth

import (
	"context"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

const (
	defaultOwnerRoleName         = "Owner"
	defaultOwnerRoleDescription  = "Workspace owner with full access"
	defaultAdminRoleName         = "Admin"
	defaultAdminRoleDescription  = "Manages the workspace, its members and its content"
	defaultViewerRoleName        = "Viewer"
	defaultViewerRoleDescription = "Read-only access to the workspace content"
)

// allWorkspaceObjectTypes mirrors the object types the app checks permissions on.
func allWorkspaceObjectTypes() []repository.ObjectType {
	return []repository.ObjectType{
		repository.UserObjectType,
		repository.WorkspaceObjectType,
		repository.WorkspaceInviteObjectType,
		repository.FormObjectType,
		repository.FormResponsesObjectType,
		repository.FormAnalysisObjectType,
		repository.PermissionObjectType,
		repository.RoleObjectType,
		repository.ActivityObjectType,
		repository.CalendarEventObjectType,
		repository.TaskObjectType,
		repository.ProjectObjectType,
		repository.WorkflowObjectType,
	}
}

func permissionsFor(objectTypes []repository.ObjectType, level repository.PermissionLevel) repository.RolePermissions {
	permissions := make(repository.RolePermissions, 0, len(objectTypes))
	for _, objectType := range objectTypes {
		permissions = append(permissions, repository.SingleRolePermission{
			ObjectType: objectType,
			Level:      level,
		})
	}
	return permissions
}

type defaultRole struct {
	name        string
	description string
	permissions repository.RolePermissions
}

func defaultRoles() []defaultRole {
	return []defaultRole{
		{
			name:        defaultOwnerRoleName,
			description: defaultOwnerRoleDescription,
			permissions: permissionsFor([]repository.ObjectType{repository.WorkspaceObjectType}, repository.PermissionLevelAdmin),
		},
		{
			name:        defaultAdminRoleName,
			description: defaultAdminRoleDescription,
			permissions: permissionsFor(allWorkspaceObjectTypes(), repository.PermissionLevelRead|repository.PermissionLevelCreate|repository.PermissionLevelUpdate|repository.PermissionLevelDelete|repository.PermissionLevelExport),
		},
		{
			name:        defaultMemberRoleName,
			description: defaultMemberRoleDescription,
			permissions: DefaultMemberRolePermissions(),
		},
		{
			name:        defaultViewerRoleName,
			description: defaultViewerRoleDescription,
			permissions: permissionsFor(
				[]repository.ObjectType{
					repository.WorkspaceObjectType,
					repository.FormObjectType,
					repository.FormResponsesObjectType,
					repository.FormAnalysisObjectType,
					repository.ActivityObjectType,
					repository.CalendarEventObjectType,
					repository.TaskObjectType,
					repository.ProjectObjectType,
					repository.WorkflowObjectType,
				},
				repository.PermissionLevelRead,
			),
		},
	}
}

// seedDefaultRoles gives a new workspace its Owner, Admin, Member and Viewer
// roles, and puts the creator in the Owner role, so the roles page is useful
// from the first visit instead of empty.
func seedDefaultRoles(ctx context.Context, queries roleQueries, workspaceId, createdById uuid.UUID) error {
	for _, role := range defaultRoles() {
		roleId, err := utils.GenerateUuidV7()
		if err != nil {
			return err
		}
		description := role.description
		if err := queries.CreateRole(ctx, repository.CreateRoleParams{
			ID:          roleId,
			Name:        role.name,
			Description: &description,
			Permissions: role.permissions,
			WorkspaceID: workspaceId,
			CreatedByID: createdById,
		}); err != nil {
			return err
		}

		if role.name == defaultOwnerRoleName {
			if _, err := queries.AddUserToRole(ctx, repository.AddUserToRoleParams{
				RoleID:      roleId,
				UserID:      createdById,
				WorkspaceID: workspaceId,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
