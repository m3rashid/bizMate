// Package roles owns the workspace role rules shared by the invite flow and
// the agent tools: which role invitees receive and who may grant it.
package roles

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bizMate/repository"
	"bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
)

const (
	DefaultMemberRoleName        = "Member"
	DefaultMemberRoleDescription = "Default role for invited workspace members"
)

// ErrInviteRoleNotGrantable refuses an invite role that carries powers the
// inviter does not hold; invite-create must not become privilege escalation.
var ErrInviteRoleNotGrantable = errors.New("invite role grants permissions the inviter does not hold")

// Queries is the slice of repository.Queries invite role handling needs; both
// the plain and transaction-bound queries satisfy it.
type Queries interface {
	GetAllRolesByWorkspaceId(context.Context, uuid.UUID) ([]repository.Role, error)
	GetRolesByUserId(context.Context, repository.GetRolesByUserIdParams) ([]repository.Role, error)
	GetUserBarePermissions(context.Context, repository.GetUserBarePermissionsParams) ([]repository.BarePermission, error)
	CreateRole(context.Context, repository.CreateRoleParams) error
	AddUserToRole(context.Context, repository.AddUserToRoleParams) (int64, error)
}

// HeldPermissions is everything a user can exercise in a workspace: the
// permissions of their roles plus any bare grants.
func HeldPermissions(ctx context.Context, queries Queries, userId, workspaceId uuid.UUID) (repository.RolePermissions, error) {
	userRoles, err := queries.GetRolesByUserId(ctx, repository.GetRolesByUserIdParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return nil, fmt.Errorf("listing user roles: %w", err)
	}

	barePermissions, err := queries.GetUserBarePermissions(ctx, repository.GetUserBarePermissionsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return nil, fmt.Errorf("listing user permissions: %w", err)
	}

	held := repository.RolePermissions{}
	for _, role := range userRoles {
		held = append(held, role.Permissions...)
	}
	for _, bare := range barePermissions {
		held = append(held, repository.SingleRolePermission{
			ObjectType: bare.ObjectType,
			ObjectID:   bare.ObjectID,
			UserID:     bare.UserID,
			Level:      bare.Level,
		})
	}
	return held, nil
}

// RequireCanGrantRole refuses a role carrying powers the grantor does not
// hold themselves, the same rule role creation and bare grants already follow.
func RequireCanGrantRole(ctx context.Context, queries Queries, grantorId, workspaceId uuid.UUID, rolePermissions repository.RolePermissions) error {
	held, err := HeldPermissions(ctx, queries, grantorId, workspaceId)
	if err != nil {
		return err
	}
	if !permissions.CanGrantPermissions(held, rolePermissions) {
		return ErrInviteRoleNotGrantable
	}
	return nil
}

func DefaultMemberRolePermissions() repository.RolePermissions {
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
		repository.TaskObjectType,
		repository.ProjectObjectType,
		repository.WorkflowObjectType,
	}

	perms := make(repository.RolePermissions, 0, len(objectTypes))
	for _, objectType := range objectTypes {
		perms = append(perms, repository.SingleRolePermission{
			ObjectType: objectType,
			Level:      repository.PermissionLevelRead,
		})
	}
	return perms
}

// EnsureMemberRole returns the workspace's "Member" role, creating it with
// default read access and the inviter as creator when it does not exist. The
// role is only handed out when the inviter could grant its permissions, so a
// workspace role merely named "Member" cannot confer powers the inviter lacks.
func EnsureMemberRole(ctx context.Context, queries Queries, workspaceId, createdById uuid.UUID) (repository.Role, error) {
	workspaceRoles, err := queries.GetAllRolesByWorkspaceId(ctx, workspaceId)
	if err != nil {
		return repository.Role{}, fmt.Errorf("listing workspace roles: %w", err)
	}
	for _, role := range workspaceRoles {
		if strings.EqualFold(role.Name, DefaultMemberRoleName) {
			if err := RequireCanGrantRole(ctx, queries, createdById, workspaceId, role.Permissions); err != nil {
				return repository.Role{}, err
			}
			return role, nil
		}
	}

	rolePermissions := DefaultMemberRolePermissions()
	// check before creating so a refused invite leaves no stray role behind
	if err := RequireCanGrantRole(ctx, queries, createdById, workspaceId, rolePermissions); err != nil {
		return repository.Role{}, err
	}

	roleId, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.Role{}, fmt.Errorf("generating role id: %w", err)
	}
	description := DefaultMemberRoleDescription
	if err := queries.CreateRole(ctx, repository.CreateRoleParams{
		ID:          roleId,
		Name:        DefaultMemberRoleName,
		Description: &description,
		Permissions: rolePermissions,
		WorkspaceID: workspaceId,
		CreatedByID: createdById,
	}); err != nil {
		return repository.Role{}, fmt.Errorf("creating default member role: %w", err)
	}

	return repository.Role{
		ID:          roleId,
		Name:        DefaultMemberRoleName,
		Description: &description,
		Permissions: rolePermissions,
		WorkspaceID: workspaceId,
		CreatedByID: createdById,
	}, nil
}

// AssignDefaultMemberRole puts an accepting invitee into the Member role; it
// runs in the acceptance transaction so a member never joins without a role.
func AssignDefaultMemberRole(ctx context.Context, queries Queries, invite repository.WorkspaceInvite, userId uuid.UUID) error {
	role, err := EnsureMemberRole(ctx, queries, invite.WorkspaceID, invite.CreatedByID)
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
