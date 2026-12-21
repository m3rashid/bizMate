package auth

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/mailer"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/accounts"
	"bizMate/internal/services/workspaces"
	"context"
	"errors"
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

	queries := httpx.QueriesFromContext(r.Context())
	if _, err := queries.GetWorkspaceById(r.Context(), workspaceUuid); err != nil {
		return httpx.NewError(http.StatusBadRequest)
	}

	// unauthenticated existence check: expose validity only, not workspace data
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(true, i18n.ToLocalStringCtx(r.Context(), "Valid Workspace")))
	return nil
}

func getWorkspaces(w http.ResponseWriter, r *http.Request) error {
	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())

	queries := httpx.QueriesFromContext(r.Context())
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

	workspace, err := workspaces.Create(r.Context(), httpx.QueriesFromContext(r.Context()), userId, workspaces.CreateInput{
		Name:        reqBody.Name,
		Color:       reqBody.Color,
		Description: reqBody.Description,
	})
	if err != nil {
		go jobs.LogErrorFor(create_workspace, userEmail, uuid.Nil, repository.WorkspaceObjectType, err)
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(create_workspace, userEmail, workspace.ID, repository.WorkspaceObjectType, repository.LogData{"name": workspace.Name})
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

	queries := httpx.QueriesFromContext(r.Context())
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID == reqBody.UserID {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Transfer workspace ownership before removing the owner"))
	}
	if err := workspaces.RemoveMember(r.Context(), queries, workspaceId, reqBody.UserID); err != nil {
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

	queries := httpx.QueriesFromContext(r.Context())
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

	queries := httpx.QueriesFromContext(r.Context())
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
	if user.Provider == repository.PROVIDER_CREDENTIALS && !accounts.ComparePassword(user.Password, reqBody.Password) {
		return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Password is incorrect"))
	}

	// the soft delete and access cleanup must commit together: a deleted workspace with reachable members is unrecoverable.
	if err := workspaces.Delete(r.Context(), queries, workspaceId); err != nil {
		if errors.Is(err, workspaces.ErrWorkspaceNotFound) {
			return httpx.NewError(http.StatusNotFound)
		}
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	// Drafts and views have no FK to workspaces: drop them instead of waiting for retention.
	// Best-effort after the commit: the workspace is already gone, so a cleanup failure must not fail the request.
	if err := queries.DeleteFormDraftsByWorkspace(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": "form drafts cleanup failed: " + err.Error()})
	}
	if err := queries.DeleteFormViewsByWorkspace(r.Context(), workspaceId); err != nil {
		go jobs.LogError(delete_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": "form views cleanup failed: " + err.Error()})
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

	queries := httpx.QueriesFromContext(r.Context())
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID != callerId {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Only the workspace owner can transfer ownership"))
	}

	if err := workspaces.TransferOwnership(r.Context(), queries, workspaceId, reqBody.UserID); err != nil {
		switch {
		case errors.Is(err, workspaces.ErrNewOwnerNotMember):
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "The new owner must be a member of the workspace"))
		case errors.Is(err, workspaces.ErrWorkspaceNotFound):
			return httpx.NewError(http.StatusNotFound)
		}
		go jobs.LogError(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	// the workspace stays active and every member keeps access: only the owner changes
	go jobs.LogInfo(transfer_workspace_ownership, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"new_owner_id": reqBody.UserID.String()})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Workspace ownership transferred successfully")))
	return nil
}

func leaveWorkspace(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	queries := httpx.QueriesFromContext(r.Context())
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID == userId {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Transfer workspace ownership before leaving"))
	}

	if err := workspaces.RemoveMember(r.Context(), queries, workspaceId, userId); err != nil {
		go jobs.LogError(leave_workspace, userEmail, workspaceId, repository.WorkspaceObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(leave_workspace, userEmail, workspaceId, repository.WorkspaceObjectType)
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "You left the workspace")))
	return nil
}
