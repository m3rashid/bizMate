package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

const (
	defaultMemberRoleName        = "Member"
	defaultMemberRoleDescription = "Default role for invited workspace members"
)

// roleQueries is the slice of repository.Queries invite role handling needs;
// both the plain and transaction-bound queries satisfy it.
type roleQueries interface {
	GetAllRolesByWorkspaceId(context.Context, uuid.UUID) ([]repository.Role, error)
	GetRolesByUserId(context.Context, repository.GetRolesByUserIdParams) ([]repository.Role, error)
	CreateRole(context.Context, repository.CreateRoleParams) error
	AddUserToRole(context.Context, repository.AddUserToRoleParams) (int64, error)
}

func defaultMemberRolePermissions() repository.RolePermissions {
	objectTypes := []repository.ObjectType{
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
	}

	permissions := make(repository.RolePermissions, 0, len(objectTypes))
	for _, objectType := range objectTypes {
		permissions = append(permissions, repository.SingleRolePermission{
			ObjectType: objectType,
			Level:      repository.PermissionLevelRead,
		})
	}
	return permissions
}

// ensureMemberRole returns the workspace's "Member" role, creating it with
// default read access and the inviter as creator when it does not exist.
func ensureMemberRole(ctx context.Context, queries roleQueries, workspaceId, createdById uuid.UUID) (repository.Role, error) {
	roles, err := queries.GetAllRolesByWorkspaceId(ctx, workspaceId)
	if err != nil {
		return repository.Role{}, fmt.Errorf("listing workspace roles: %w", err)
	}
	for _, role := range roles {
		if strings.EqualFold(role.Name, defaultMemberRoleName) {
			return role, nil
		}
	}

	roleId, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.Role{}, fmt.Errorf("generating role id: %w", err)
	}
	description := defaultMemberRoleDescription
	permissions := defaultMemberRolePermissions()
	if err := queries.CreateRole(ctx, repository.CreateRoleParams{
		ID:          roleId,
		Name:        defaultMemberRoleName,
		Description: &description,
		Permissions: permissions,
		WorkspaceID: workspaceId,
		CreatedByID: createdById,
	}); err != nil {
		return repository.Role{}, fmt.Errorf("creating default member role: %w", err)
	}

	return repository.Role{
		ID:          roleId,
		Name:        defaultMemberRoleName,
		Description: &description,
		Permissions: permissions,
		WorkspaceID: workspaceId,
		CreatedByID: createdById,
	}, nil
}

// assignDefaultMemberRole puts an accepting invitee into the Member role; it
// runs in the acceptance transaction so a member never joins without a role.
func assignDefaultMemberRole(ctx context.Context, queries roleQueries, invite repository.WorkspaceInvite, userId uuid.UUID) error {
	role, err := ensureMemberRole(ctx, queries, invite.WorkspaceID, invite.CreatedByID)
	if err != nil {
		return err
	}

	// a returning member may still hold the role from before; the relation
	// primary key would reject the duplicate and roll back their acceptance
	userRoles, err := queries.GetRolesByUserId(ctx, repository.GetRolesByUserIdParams{
		UserID:      userId,
		WorkspaceID: invite.WorkspaceID,
	})
	if err != nil {
		return fmt.Errorf("listing invitee roles: %w", err)
	}
	for _, userRole := range userRoles {
		if userRole.ID == role.ID {
			return nil
		}
	}

	rowsAffected, err := queries.AddUserToRole(ctx, repository.AddUserToRoleParams{
		RoleID:      role.ID,
		UserID:      userId,
		WorkspaceID: invite.WorkspaceID,
	})
	if err != nil {
		return fmt.Errorf("assigning default member role: %w", err)
	}
	if rowsAffected == 0 {
		return errors.New("assigning default member role: user or role not found in workspace")
	}
	return nil
}
