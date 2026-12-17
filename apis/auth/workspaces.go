package auth

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"
	"bizMate/shared"
	"context"
	"net/http"

	"github.com/google/uuid"
)

func checkWorkspace(w http.ResponseWriter, r *http.Request) error {
	_workspaceId := r.PathValue("workspaceId")
	if _workspaceId == "" {
		return httpx.NewError(http.StatusBadRequest)
	}

	workspaceUuid, err := shared.StringToUuid(_workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	if workspaceUuid == uuid.Nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if _, err := queries.GetWorkspaceById(r.Context(), workspaceUuid); err != nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	// unauthenticated existence check: expose validity only, not workspace data
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(true, i18n.ToLocalStringCtx(r.Context(), "Valid Workspace")))
	return nil
}

func getWorkspaces(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspaces, err := queries.GetCurrentUserWorkspaces(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	if len(workspaces) == 0 {
		workspaces = []repository.Workspace{}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkspacesFromModels(workspaces), i18n.ToLocalStringCtx(r.Context(), "Users workspaces fetched successfully")))
	return nil
}

func createWorkspace(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}
	reqBody := contracts.CreateWorkspaceReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, uuid.Nil, repository.WorkspaceObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	newWorkspaceId, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	newBarePermissionId, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	txQueries := queries.WithTx(tx)

	workspace, err := txQueries.CreateWorkspace(r.Context(), repository.CreateWorkspaceParams{
		ID:          newWorkspaceId,
		CreatedByID: userId,
		Name:        reqBody.Name,
		Color:       reqBody.Color,
		Description: &reqBody.Description,
	})

	if err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, newWorkspaceId, repository.WorkspaceObjectType, err)
		_ = tx.Rollback(r.Context())
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err = txQueries.AddUserToWorkspace(r.Context(), repository.AddUserToWorkspaceParams{
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
	}); err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, newWorkspaceId, repository.WorkspaceObjectType, err)
		_ = tx.Rollback(r.Context())
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := txQueries.AddBarePermissionToUser(r.Context(), repository.AddBarePermissionToUserParams{
		ID:          newBarePermissionId,
		UserID:      userId,
		WorkspaceID: newWorkspaceId,
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelAdmin,
	}); err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, newWorkspaceId, repository.WorkspaceObjectType, err)
		_ = tx.Rollback(r.Context())
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := seedDefaultRoles(r.Context(), txQueries, newWorkspaceId, userId); err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, newWorkspaceId, repository.WorkspaceObjectType, err)
		_ = tx.Rollback(r.Context())
		return httpx.NewError(http.StatusInternalServerError)
	}

	err = tx.Commit(r.Context())
	if err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, newWorkspaceId, repository.WorkspaceObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}
	go jobs.LogInfo(
		create_workspace,
		userEmail,
		newWorkspaceId,
		repository.WorkspaceObjectType,
		repository.LogData{"name": workspace.Name},
	)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkspaceFromModel(workspace), i18n.ToLocalStringCtx(r.Context(), "Workspace created successfully")))
	return nil
}

func removeUserFromWorkspace(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	if userId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}
	reqBody := contracts.RemoveUserFromWorkspaceReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go jobs.LogErrorFor(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, err)
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID == reqBody.UserID {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Transfer workspace ownership before removing the owner"))
	}
	if err := removeMemberAndGrants(r.Context(), queries, reqBody.UserID, workspaceId); err != nil {
		go jobs.LogErrorFor(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(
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
			jobs.LogError(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
			return
		}
		workspace, err := queries.GetWorkspaceById(context.Background(), workspaceId)
		if err != nil {
			jobs.LogError(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
			return
		}
		if err := mailer.Enqueue(context.Background(), queries, mailer.EmailRemovedFromWorkspaceStatusUpdateToUser(
			removedUser.Locale,
			removedUser.Email,
			removedUser.Name,
			workspace.Name,
		)); err != nil {
			jobs.LogErrorFor(remove_user_from_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, err)
		}
	}()
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "User removed from workspace successfully")))
	return nil
}

func updateWorkspace(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.UpdateWorkspaceReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.UpdateWorkspace(r.Context(), repository.UpdateWorkspaceParams{
		ID:          workspaceId,
		Name:        reqBody.Name,
		Color:       reqBody.Color,
		Description: &reqBody.Description,
	})
	if err != nil {
		go jobs.LogError(update_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(update_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"name": workspace.Name})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkspaceFromModel(workspace), i18n.ToLocalStringCtx(r.Context(), "Workspace updated successfully")))
	return nil
}

func deleteWorkspace(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.DeleteWorkspaceReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}

	// only the owner may destroy the workspace, admins can manage it otherwise
	if workspace.CreatedByID != userId {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Only the workspace owner can delete it"))
	}

	user, err := queries.GetUserById(r.Context(), userId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if user.Provider == repository.PROVIDER_CREDENTIALS && !comparePasswords(user.Password, reqBody.Password) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Password is incorrect"))
	}

	// the soft delete and access cleanup must commit together: a deleted workspace with reachable members is unrecoverable.
	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	rows, err := txQueries.SoftDeleteWorkspace(r.Context(), workspaceId)
	if err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusNotFound)
	}

	// a soft delete alone leaves members and invites reaching the workspace; drop both in the same request.
	if err := txQueries.RemoveAllUsersFromWorkspace(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.DeleteWorkspaceInvites(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	// public form routes skip membership: close the workspace's forms so anonymous links stop serving and accepting
	if err := txQueries.DeleteWorkspaceForms(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	// forms are soft-deleted, so no cascade fires: purge responses in the same transaction or they outlive the workspace
	if err := txQueries.PurgeFormResponsesByWorkspace(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	// the agent estate must stop with the workspace: schedules would otherwise keep spending credits nobody can see.
	if err := txQueries.PauseAllAgentsInWorkspace(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.DisableAllAgentSchedulesInWorkspace(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.RevokeWorkspaceConnectionTokens(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if _, err := txQueries.RevokeWorkspaceConnections(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	// Mongo data has no FK to Postgres: drop the workspace's drafts and views instead of waiting for their TTLs.
	// Best-effort after the commit: the workspace is already gone, so a cleanup failure must not fail the request.
	if mongoConn, err := dbx.GetMongoDB(); err == nil {
		if err := repository.DeleteFormDraftsByWorkspace(r.Context(), mongoConn, workspaceId); err != nil {
			go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": "mongo drafts cleanup failed: " + err.Error()})
		}
		if err := repository.DeleteFormViewsByWorkspace(r.Context(), mongoConn, workspaceId); err != nil {
			go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": "mongo views cleanup failed: " + err.Error()})
		}
	}

	go jobs.LogInfo(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Workspace deleted successfully")))
	return nil
}

func transferWorkspaceOwnership(w http.ResponseWriter, r *http.Request) error {
	callerId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.TransferWorkspaceOwnershipReq{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.UserID == callerId {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "You already own this workspace"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID != callerId {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Only the workspace owner can transfer ownership"))
	}

	member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      reqBody.UserID,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !member {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "The new owner must be a member of the workspace"))
	}

	// the new owner must be able to administer the workspace afterwards
	if err := ensureWorkspaceAdmin(r.Context(), queries, reqBody.UserID, workspaceId); err != nil {
		go jobs.LogError(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	rows, err := queries.TransferWorkspaceOwnership(r.Context(), repository.TransferWorkspaceOwnershipParams{
		ID:          workspaceId,
		CreatedByID: reqBody.UserID,
	})
	if err != nil {
		go jobs.LogError(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if rows == 0 {
		return httpx.NewError(http.StatusNotFound)
	}

	// the workspace stays active and every member keeps access: only the owner changes
	go jobs.LogInfo(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"new_owner_id": reqBody.UserID.String()})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Workspace ownership transferred successfully")))
	return nil
}

// ensureWorkspaceAdmin grants bare workspace admin if absent; role duplicates are harmless, permissions are additive.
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

func leaveWorkspace(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID == userId {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Transfer workspace ownership before leaving"))
	}

	if err := removeMemberAndGrants(r.Context(), queries, userId, workspaceId); err != nil {
		go jobs.LogError(leave_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(leave_workspace, userEmail, workspaceId, repository.WorkspaceObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "You left the workspace")))
	return nil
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

func removeMemberAndGrants(ctx context.Context, queries *repository.Queries, userId, workspaceId uuid.UUID) error {
	// one transaction for the membership and what it carried: a partial failure would strand grants or pause agents
	pool, err := dbx.GetPostgresDB()
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	if err := txQueries.RemoveUserFromWorkspace(ctx, repository.RemoveUserFromWorkspaceParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	if err := txQueries.RemoveUserFromAllRoles(ctx, repository.RemoveUserFromAllRolesParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	if err := txQueries.RemoveUserFromAllProjects(ctx, repository.RemoveUserFromAllProjectsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	if err := txQueries.RemoveAllBarePermissionsForUser(ctx, repository.RemoveAllBarePermissionsForUserParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return err
	}
	if err := purgeMemberNotificationData(ctx, txQueries, userId, workspaceId); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// after the commit: a failure here is logged but must not undo the removal
	pauseAgentsForDepartingMember(ctx, queries, userId, workspaceId)
	return nil
}

// purgeMemberNotificationData drops a removed member's notification rows and per-workspace preferences.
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
