package auth

import (
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/utils"
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func checkWorkspace(ctx *fiber.Ctx) error {
	_workspaceId := ctx.Params("workspaceId")
	if _workspaceId == "" {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	workspaceUuid, err := utils.StringToUuid(_workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if workspaceUuid == uuid.Nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if _, ok := getWorkSpaceFromCache(workspaceUuid); ok {
		// unauthenticated existence check: expose validity only, not workspace data
		return ctx.Status(fiber.StatusOK).JSON(
			utils.SendResponse(true, i18n.ToLocalString(ctx, "Valid Workspace")),
		)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(ctx.Context(), workspaceUuid)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest)
	}

	go addWorkSpaceToCache(workspace)
	// unauthenticated existence check: expose validity only, not workspace data
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(true, i18n.ToLocalString(ctx, "Valid Workspace")),
	)
}

func getWorkspaces(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspaces, err := queries.GetCurrentUserWorkspaces(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	for _, workspace := range workspaces {
		go addWorkSpaceToCache(workspace)
	}

	if len(workspaces) == 0 {
		workspaces = []repository.Workspace{}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(workspaces, i18n.ToLocalString(ctx, "Users workspaces fetched successfully")),
	)
}

func createWorkspace(ctx *fiber.Ctx) error {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}
	reqBody := createWorkspaceReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			uuid.Nil,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	newWorkspaceId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	newBarePermissionId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	txQueries := queries.WithTx(tx)

	workspace, err := txQueries.CreateWorkspace(ctx.Context(), repository.CreateWorkspaceParams{
		ID:          newWorkspaceId,
		CreatedByID: userId,
		Name:        reqBody.Name,
		Color:       reqBody.Color,
		Description: &reqBody.Description,
	})

	if err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err = txQueries.AddUserToWorkspace(ctx.Context(), repository.AddUserToWorkspaceParams{
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
	}); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := txQueries.AddBarePermissionToUser(ctx.Context(), repository.AddBarePermissionToUserParams{
		ID:          newBarePermissionId,
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelAdmin,
	}); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := seedDefaultRoles(ctx.Context(), txQueries, newWorkspaceId, userId); err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		_ = tx.Rollback(ctx.Context())
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	err = tx.Commit(ctx.Context())
	if err != nil {
		go utils.LogError(
			create_workspace,
			userEmail,
			newWorkspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	go addWorkSpaceToCache(workspace)
	go utils.LogInfo(
		create_workspace,
		userEmail,
		newWorkspaceId,
		repository.WorkspaceObjectType,
		repository.LogData{"name": workspace.Name},
	)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(workspace, i18n.ToLocalString(ctx, "Workspace created successfully")),
	)
}

func removeUserFromWorkspace(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	if userId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}
	reqBody := removeUserFromWorkspaceReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		go utils.LogError(
			remove_user_from_workspace,
			userEmail,
			workspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if workspace.CreatedByID == reqBody.UserID {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Transfer workspace ownership before removing the owner"))
	}
	if err := removeMemberAndGrants(ctx.Context(), queries, reqBody.UserID, workspaceId); err != nil {
		go utils.LogError(
			remove_user_from_workspace,
			userEmail,
			workspaceId,
			repository.WorkspaceObjectType,
			repository.LogData{"error": err.Error()},
		)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(
		remove_user_from_workspace,
		userEmail,
		workspaceId,
		repository.WorkspaceObjectType,
		repository.LogData{"userId": reqBody.UserID.String()},
	)
	go func() {
		// removal notification is best-effort: a missing mailer config must not block removal
		removedUser, err := queries.GetUserById(context.Background(), reqBody.UserID)
		if err != nil {
			utils.LogError(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
			return
		}
		workspace, err := queries.GetWorkspaceById(context.Background(), workspaceId)
		if err != nil {
			utils.LogError(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
			return
		}
		if err := mailer.Enqueue(context.Background(), queries, mailer.EmailRemovedFromWorkspaceStatusUpdateToUser(
			removedUser.Locale,
			removedUser.Email,
			removedUser.Name,
			workspace.Name,
		)); err != nil {
			utils.LogError(
				remove_user_from_workspace,
				userEmail,
				workspaceId,
				repository.WorkspaceObjectType,
				repository.LogData{"error": err.Error()},
			)
		}
	}()
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "User removed from workspace successfully")),
	)
}

func updateWorkspace(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := updateWorkspaceReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.UpdateWorkspace(ctx.Context(), repository.UpdateWorkspaceParams{
		ID:          workspaceId,
		Name:        reqBody.Name,
		Color:       reqBody.Color,
		Description: &reqBody.Description,
	})
	if err != nil {
		go utils.LogError(update_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go addWorkSpaceToCache(workspace)
	go utils.LogInfo(update_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"name": workspace.Name})
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(workspace, i18n.ToLocalString(ctx, "Workspace updated successfully")),
	)
}

func deleteWorkspace(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := deleteWorkspaceReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}

	// only the owner may destroy the workspace, admins can manage it otherwise
	if workspace.CreatedByID != userId {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "Only the workspace owner can delete it"))
	}

	user, err := queries.GetUserById(ctx.Context(), userId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if user.Provider == repository.PROVIDER_CREDENTIALS && !comparePasswords(user.Password, reqBody.Password) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Password is incorrect"))
	}

	// the soft delete and the access cleanup must commit together: a deleted
	// workspace whose members still have access would be unrecoverable
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	rows, err := txQueries.SoftDeleteWorkspace(ctx.Context(), workspaceId)
	if err != nil {
		go utils.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusNotFound)
	}

	// a soft delete alone would leave members and invites able to reach the
	// workspace through the membership check, so drop both in the same request
	if err := txQueries.RemoveAllUsersFromWorkspace(ctx.Context(), workspaceId); err != nil {
		go utils.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := txQueries.DeleteWorkspaceInvites(ctx.Context(), workspaceId); err != nil {
		go utils.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	// public form routes do not check membership: close the workspace's forms
	// so existing anonymous links stop serving and accepting responses
	if err := txQueries.DeleteWorkspaceForms(ctx.Context(), workspaceId); err != nil {
		go utils.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	// forms are soft-deleted, so the database cascade never fires: purge the
	// stored responses in the same transaction or they outlive the workspace
	if err := txQueries.PurgeFormResponsesByWorkspace(ctx.Context(), workspaceId); err != nil {
		go utils.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		go utils.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go removeWorkSpaceFromCache(workspaceId)
	go utils.LogInfo(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Workspace deleted successfully")),
	)
}

func transferWorkspaceOwnership(ctx *fiber.Ctx) error {
	callerId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := transferWorkspaceOwnershipReq{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if reqBody.UserID == callerId {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "You already own this workspace"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if workspace.CreatedByID != callerId {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "Only the workspace owner can transfer ownership"))
	}

	member, err := queries.IsUserWorkspaceMember(ctx.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      reqBody.UserID,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !member {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "The new owner must be a member of the workspace"))
	}

	// the new owner must be able to administer the workspace afterwards
	if err := ensureWorkspaceAdmin(ctx.Context(), queries, reqBody.UserID, workspaceId); err != nil {
		go utils.LogError(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	rows, err := queries.TransferWorkspaceOwnership(ctx.Context(), repository.TransferWorkspaceOwnershipParams{
		ID:          workspaceId,
		CreatedByID: reqBody.UserID,
	})
	if err != nil {
		go utils.LogError(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if rows == 0 {
		return fiber.NewError(fiber.StatusNotFound)
	}

	// the workspace stays active and every member keeps access: only the owner changes
	go removeWorkSpaceFromCache(workspaceId)
	go utils.LogInfo(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"new_owner_id": reqBody.UserID.String()})
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Workspace ownership transferred successfully")),
	)
}

// ensureWorkspaceAdmin grants the workspace-level admin bare permission when
// the user does not already hold it directly. A role may already grant it; the
// duplicate is harmless because permissions are additive.
func ensureWorkspaceAdmin(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) error {
	barePermissions, err := queries.GetUserBarePermissions(ctx, repository.GetUserBarePermissionsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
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

	id, err := utils.GenerateUuidV7()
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

func leaveWorkspace(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound)
	}
	if workspace.CreatedByID == userId {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Transfer workspace ownership before leaving"))
	}

	if err := removeMemberAndGrants(ctx.Context(), queries, userId, workspaceId); err != nil {
		go utils.LogError(leave_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(leave_workspace, userEmail, workspaceId, repository.WorkspaceObjectType)
	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "You left the workspace")),
	)
}

// removeMemberAndGrants drops the membership together with the roles and bare
// permissions it carried, so a later re-invite cannot restore old access.
// pauseAgentsForDepartingMember stops everything a departing member's agents
// could still do: runs fail closed on paused agents and connections are cut.
func pauseAgentsForDepartingMember(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) {
	agents, err := queries.ListAgentsByOwner(ctx, repository.ListAgentsByOwnerParams{WorkspaceID: workspaceId, OwnerID: userId})
	if err == nil {
		for _, agent := range agents {
			_, _ = queries.UpdateAgentStatus(ctx, repository.UpdateAgentStatusParams{ID: agent.ID, WorkspaceID: workspaceId, Status: "paused"})
			_ = queries.CancelPendingApprovalsForAgent(ctx, agent.ID)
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

func removeMemberAndGrants(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) error {
	pauseAgentsForDepartingMember(ctx, queries, userId, workspaceId)
	if err := queries.RemoveUserFromWorkspace(ctx, repository.RemoveUserFromWorkspaceParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	if err := queries.RemoveUserFromAllRoles(ctx, repository.RemoveUserFromAllRolesParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	if err := queries.RemoveAllBarePermissionsForUser(ctx, repository.RemoveAllBarePermissionsForUserParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	return purgeMemberNotificationData(ctx, queries, userId, workspaceId)
}

// purgeMemberNotificationData drops what a removed member would otherwise keep
// receiving: notification rows and their per-workspace preferences.
func purgeMemberNotificationData(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) error {
	if err := queries.DeleteNotificationsForUserInWorkspace(ctx, repository.DeleteNotificationsForUserInWorkspaceParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	return queries.DeleteNotificationPreferencesForUserInWorkspace(ctx, repository.DeleteNotificationPreferencesForUserInWorkspaceParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
}
