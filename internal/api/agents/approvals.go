package agents

import (
	"encoding/json"
	"errors"
	"net/http"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	agentdomain "bizMate/internal/domain/agents"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func listApprovals(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	queries := httpx.QueriesFromContext(r.Context())

	// managers see the whole workspace's pending approvals; everyone else sees their own
	ownerID := pgtype.UUID{Bytes: userId, Valid: true}
	if permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		ownerID = pgtype.UUID{}
	}

	cards, err := queries.ListPendingApprovalCards(r.Context(), repository.ListPendingApprovalCardsParams{
		WorkspaceID: workspaceId,
		OwnerID:     ownerID,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.ApprovalCardsFromRows(cards), i18n.ToLocalStringCtx(r.Context(), "Approvals fetched successfully")),
	)
	return nil
}

func getApproval(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	approvalId, err := shared.StringToUuid(r.PathValue("approvalId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval ID"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	approval, err := queries.GetApprovalRequest(r.Context(), approvalId)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	action, err := queries.GetAgentAction(r.Context(), approval.ActionID)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	run, err := queries.GetAgentRun(r.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if approval.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot view this approval"))
	}

	agent, err := queries.GetAgentById(r.Context(), run.AgentID)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	detail := contracts.ApprovalDetail{
		Approval: contracts.ApprovalRequestFromModel(approval),
		Action: contracts.ApprovalAction{
			ID:         action.ID,
			ToolName:   action.ToolName,
			Risk:       action.Risk,
			ObjectType: action.ObjectType,
			ObjectID:   action.ObjectID,
			Status:     action.Status,
			Input:      rawJson(action.Input),
			Diff:       rawJson(action.Diff),
		},
		Run:   contracts.ApprovalRun{ID: run.ID, Prompt: run.Prompt, Status: run.Status},
		Agent: contracts.ApprovalAgent{ID: agent.ID, Name: agent.Name},
	}
	if action.UndoExpiresAt.Valid {
		expires := action.UndoExpiresAt.Time
		detail.Action.UndoExpiresAt = &expires
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Approval fetched successfully")),
	)
	return nil
}

// rawJson keeps jsonb columns as JSON instead of base64-encoded bytes.
func rawJson(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return json.RawMessage(raw)
}

func decideApproval(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	approvalId, err := shared.StringToUuid(r.PathValue("approvalId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid approval ID"))
	}

	var req contracts.DecideApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Decision must be approve or reject"))
	}

	decision := agentdomain.ApprovalDecision(req.Decision)
	_, err = agentdomain.DecideApproval(r.Context(), httpx.QueriesFromContext(r.Context()), agentdomain.DecideApprovalInput{
		ApprovalID:     approvalId,
		ApproverID:     userId,
		WorkspaceID:    workspaceId,
		CanManage:      permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate),
		Decision:       decision,
		Note:           req.Note,
		CorrectedInput: req.Input,
		ActorEmail:     authn.UserEmailFromContext(r.Context()),
	})
	switch {
	case err == nil:
	case errors.Is(err, agentdomain.ErrApprovalNotFound):
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Approval not found"))
	case errors.Is(err, agentdomain.ErrApprovalForbidden):
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot decide this approval"))
	case errors.Is(err, agentdomain.ErrApprovalDecided):
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This approval was already decided"))
	case errors.Is(err, agentdomain.ErrApprovalRunGone):
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This run is no longer waiting for approval"))
	case errors.Is(err, agentdomain.ErrApprovalBudget):
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "The agent has no budget left for this action"))
	case errors.Is(err, agentdomain.ErrApprovalStale):
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This action is no longer waiting for approval"))
	case errors.Is(err, agentdomain.ErrApprovalInvalidInput):
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid action input"))
	default:
		return httpx.NewError(http.StatusInternalServerError)
	}

	message := "Approval accepted"
	if decision == agentdomain.ApprovalReject {
		message = "Approval rejected"
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), message)))
	return nil
}

func undoAction(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	actionId, err := shared.StringToUuid(r.PathValue("actionId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid action ID"))
	}

	queries := httpx.QueriesFromContext(r.Context())

	action, err := queries.GetAgentAction(r.Context(), actionId)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Action not found"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	run, err := queries.GetAgentRun(r.Context(), action.RunID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && run.WorkspaceID != workspaceId) {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Action not found"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if run.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot undo this action"))
	}

	agentdomain.StartUndo(r.Context(), queries, workspaceId, action.ID)
	httpx.SendJSON(w, http.StatusAccepted, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Undo requested")))
	return nil
}

// undoRun reverses every completed, still-undoable action of one run.
func undoRun(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	queries := httpx.QueriesFromContext(r.Context())

	run, _, err := loadRunForActor(r, queries)
	if err != nil {
		return err
	}

	actions, err := queries.ListUndoableActionsForRun(r.Context(), run.ID)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	for _, action := range actions {
		agentdomain.StartUndo(r.Context(), queries, workspaceId, action.ID)
	}

	httpx.SendJSON(w, http.StatusAccepted, httpx.SendResponse(contracts.AgentUndoRequested{Requested: len(actions)}, i18n.ToLocalStringCtx(r.Context(), "Undo requested")))
	return nil
}
