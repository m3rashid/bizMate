package workspaces

import (
	"context"
	"errors"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
)

var (
	ErrWorkspaceNotFound = errors.New("workspace not found")
	ErrNewOwnerNotMember = errors.New("new owner is not a workspace member")
)

// Delete soft-deletes a workspace and closes everything reachable through it in one transaction:
// members, invites, forms and their responses, agents, schedules and connection tokens.
func Delete(ctx context.Context, queries *repository.Queries, workspaceID uuid.UUID) error {
	return queries.WithinTx(ctx, func(tx *repository.Queries) error {
		rows, err := tx.SoftDeleteWorkspace(ctx, workspaceID)
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrWorkspaceNotFound
		}

		// a soft delete alone leaves members and invites reaching the workspace; drop both in the same transaction.
		if err := tx.RemoveAllUsersFromWorkspace(ctx, workspaceID); err != nil {
			return err
		}
		if err := tx.DeleteWorkspaceInvites(ctx, workspaceID); err != nil {
			return err
		}
		// public form routes skip membership: close the workspace's forms so anonymous links stop serving and accepting.
		if err := tx.DeleteWorkspaceForms(ctx, workspaceID); err != nil {
			return err
		}
		// forms are soft-deleted, so no cascade fires: purge responses in the same transaction or they outlive the workspace.
		if err := tx.PurgeFormResponsesByWorkspace(ctx, workspaceID); err != nil {
			return err
		}
		// the agent estate must stop with the workspace: schedules would otherwise keep spending credits nobody can see.
		if err := tx.PauseAllAgentsInWorkspace(ctx, workspaceID); err != nil {
			return err
		}
		if err := tx.DisableAllAgentSchedulesInWorkspace(ctx, workspaceID); err != nil {
			return err
		}
		if err := tx.RevokeWorkspaceConnectionTokens(ctx, workspaceID); err != nil {
			return err
		}
		_, err = tx.RevokeWorkspaceConnections(ctx, workspaceID)
		return err
	})
}

// RemoveMember drops a member's membership, roles, project memberships, grants and notification data
// in one transaction, then pauses their agents so nothing keeps running for a person who left.
func RemoveMember(ctx context.Context, queries *repository.Queries, workspaceID, userID uuid.UUID) error {
	if err := queries.WithinTx(ctx, func(tx *repository.Queries) error {
		if err := tx.RemoveUserFromWorkspace(ctx, repository.RemoveUserFromWorkspaceParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
			return err
		}
		if err := tx.RemoveUserFromAllRoles(ctx, repository.RemoveUserFromAllRolesParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
			return err
		}
		if err := tx.RemoveUserFromAllProjects(ctx, repository.RemoveUserFromAllProjectsParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
			return err
		}
		if err := tx.RemoveAllBarePermissionsForUser(ctx, repository.RemoveAllBarePermissionsForUserParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
			return err
		}
		if err := purgeMemberNotificationData(ctx, tx, userID, workspaceID); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}

	// after the commit: a failure here is best-effort and must not undo the removal
	pauseAgentsForDepartingMember(ctx, queries, userID, workspaceID)
	return nil
}

// TransferOwnership makes newOwnerID the workspace owner, granting workspace admin first so they can administer it.
func TransferOwnership(ctx context.Context, queries *repository.Queries, workspaceID, newOwnerID uuid.UUID) error {
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{UserID: newOwnerID, WorkspaceID: workspaceID})
	if err != nil {
		return err
	}
	if !member {
		return ErrNewOwnerNotMember
	}

	return queries.WithinTx(ctx, func(tx *repository.Queries) error {
		if err := ensureWorkspaceAdmin(ctx, tx, newOwnerID, workspaceID); err != nil {
			return err
		}
		rows, err := tx.TransferWorkspaceOwnership(ctx, repository.TransferWorkspaceOwnershipParams{ID: workspaceID, CreatedByID: newOwnerID})
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrWorkspaceNotFound
		}
		return nil
	})
}

// ensureWorkspaceAdmin grants bare workspace admin if absent; role duplicates are harmless, permissions are additive.
func ensureWorkspaceAdmin(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) error {
	barePermissions, err := queries.GetUserBarePermissions(ctx, repository.GetUserBarePermissionsParams{UserID: userId, WorkspaceID: workspaceId})
	if err != nil {
		return err
	}
	for _, permission := range barePermissions {
		if permission.ObjectID == uuid.Nil &&
			permission.ObjectType == repository.WorkspaceObjectType &&
			permission.Level&repository.PermissionLevelAdmin != 0 {
			return nil
		}
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return err
	}
	return queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID:          id,
		UserID:      userId,
		WorkspaceID: workspaceId,
		ObjectType:  repository.WorkspaceObjectType,
		ObjectID:    uuid.Nil,
		Level:       repository.PermissionLevelAdmin,
	})
}

// pauseAgentsForDepartingMember pauses a departing member's agents (runs fail closed) and cuts connections.
func pauseAgentsForDepartingMember(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) {
	agents, err := queries.ListAgentsByOwner(ctx, repository.ListAgentsByOwnerParams{WorkspaceID: workspaceId, OwnerID: userId})
	if err == nil {
		for _, agent := range agents {
			_, _ = queries.UpdateAgentStatus(ctx, repository.UpdateAgentStatusParams{ID: agent.ID, WorkspaceID: workspaceId, Status: "paused"})
			_ = queries.CancelPendingApprovalsForAgent(ctx, agent.ID)
			_ = queries.CancelWaitingRunsForAgent(ctx, agent.ID)
		}
	}

	connections, err := queries.ListAgentConnectionsForUser(ctx, repository.ListAgentConnectionsForUserParams{UserID: userId, WorkspaceID: workspaceId})
	if err != nil {
		return
	}
	for _, connection := range connections {
		if connection.Status != "active" {
			continue
		}
		_, _ = queries.SetAgentConnectionStatus(ctx, repository.SetAgentConnectionStatusParams{ID: connection.ID, Status: "suspended"})
		_ = queries.RevokeConnectionTokens(ctx, connection.ID)
	}
}

// purgeMemberNotificationData drops a removed member's notification rows and per-workspace preferences.
func purgeMemberNotificationData(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) error {
	if err := queries.DeleteNotificationsForUserInWorkspace(ctx, repository.DeleteNotificationsForUserInWorkspaceParams{UserID: userId, WorkspaceID: workspaceId}); err != nil {
		return err
	}
	return queries.DeleteNotificationPreferencesForUserInWorkspace(ctx, repository.DeleteNotificationPreferencesForUserInWorkspaceParams{UserID: userId, WorkspaceID: workspaceId})
}
