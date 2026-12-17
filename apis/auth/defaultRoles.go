package auth

import (
	"context"

	"bizMate/repository"
	"bizMate/services/roles"
	"bizMate/shared"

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
		repository.AgentObjectType,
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
			name:        roles.DefaultMemberRoleName,
			description: roles.DefaultMemberRoleDescription,
			permissions: roles.DefaultMemberRolePermissions(),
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
					repository.AgentObjectType,
				},
				repository.PermissionLevelRead,
			),
		},
	}
}

// seedDefaultRoles gives a new workspace Owner/Admin/Member/Viewer roles, creator as Owner, so the page isn't empty.
func seedDefaultRoles(ctx context.Context, queries roles.Queries, workspaceId, createdById uuid.UUID) error {
	for _, role := range defaultRoles() {
		roleId, err := shared.GenerateUuidV7()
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
