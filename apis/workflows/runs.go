package workflows

import (
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func listRuns(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	page, limit := utils.ParsePagination(r, 50)
	paginationRes := utils.PaginationResponse[contracts.WorkflowRunListItem]{}
	paginationRes.Page = page
	paginationRes.Limit = limit

	params := repository.ListWorkflowRunsParams{
		WorkspaceID: workspaceId,
		PageOffset:  (paginationRes.Page - 1) * paginationRes.Limit,
		PageLimit:   paginationRes.Limit,
	}
	if raw := r.URL.Query().Get("workflow_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
		}
		params.WorkflowID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if raw := r.URL.Query().Get("status"); raw != "" {
		params.Status = &raw
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	runs, err := queries.ListWorkflowRuns(r.Context(), params)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	total, err := queries.CountWorkflowRuns(r.Context(), repository.CountWorkflowRunsParams{
		WorkspaceID: params.WorkspaceID,
		WorkflowID:  params.WorkflowID,
		Status:      params.Status,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkflowRunListItemsFromRows(runs)
	paginationRes.TotalDocs = total
	paginationRes.BuildPaginationResponse()
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Workflow runs fetched successfully")))
	return nil
}

func getRun(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	runId, err := utils.StringToUuid(r.PathValue("runId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	run, err := repository.New(pgConn).GetWorkflowRunById(r.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow run not found"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.WorkflowRunFromModel(run), i18n.ToLocalStringCtx(r.Context(), "Workflow run fetched successfully")))
	return nil
}

func listRunNodes(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	runId, err := utils.StringToUuid(r.PathValue("runId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	// scoping through the run keeps the node list tenant-safe
	if _, err := queries.GetWorkflowRunById(r.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId}); err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow run not found"))
	}
	nodes, err := queries.ListWorkflowRunNodes(r.Context(), runId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.WorkflowRunNodesFromModels(nodes), i18n.ToLocalStringCtx(r.Context(), "Workflow nodes fetched successfully")))
	return nil
}

func retryRunNode(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	runId, err := utils.StringToUuid(r.PathValue("runId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	run, err := queries.GetWorkflowRunById(r.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow run not found"))
	}
	if run.GraphSnapshot.IsEmpty() {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Only graph runs have nodes"))
	}
	if !utils.Env.WorkflowQueueEnabled {
		return utils.NewError(http.StatusServiceUnavailable, i18n.ToLocalStringCtx(r.Context(), "The workflow worker is not enabled"))
	}
	nodeId := r.PathValue("nodeId")

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)
	node, err := txQueries.ResetWorkflowRunNode(r.Context(), repository.ResetWorkflowRunNodeParams{RunID: runId, NodeID: nodeId})
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This node cannot be retried"))
	}
	if err := txQueries.ReopenWorkflowRun(r.Context(), repository.ReopenWorkflowRunParams{ID: runId, WorkspaceID: workspaceId}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := workflow.EnqueueNode(runId, workspaceId, nodeId); err != nil {
		return utils.NewError(http.StatusServiceUnavailable, i18n.ToLocalStringCtx(r.Context(), "Could not queue the node"))
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.WorkflowRunNodeFromModel(node), i18n.ToLocalStringCtx(r.Context(), "Workflow node retried")))
	return nil
}

func cancelRun(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	runId, err := utils.StringToUuid(r.PathValue("runId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).RequestCancelWorkflowRun(r.Context(), repository.RequestCancelWorkflowRunParams{ID: runId, WorkspaceID: workspaceId}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Workflow run canceled")))
	return nil
}

func retryRun(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())
	runId, err := utils.StringToUuid(r.PathValue("runId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	run, err := queries.GetWorkflowRunById(r.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow run not found"))
	}
	if run.Status == workflow.RunStatusQueued || run.Status == workflow.RunStatusRunning || run.Status == workflow.RunStatusWaiting {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Only finished runs can be retried"))
	}
	wf, err := queries.GetWorkflowById(r.Context(), repository.GetWorkflowByIdParams{ID: run.WorkflowID, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow not found"))
	}

	retried, err := workflow.RetryRun(r.Context(), queries, wf, run)
	if err != nil || retried == nil {
		go utils.LogError(retry_workflow_run, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": "could not retry run", "run_id": run.ID.String()})
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(retry_workflow_run, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": wf.ID.String(), "run_id": retried.ID.String(), "retry_of": run.ID.String(),
	})
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.WorkflowRunFromModel(*retried), i18n.ToLocalStringCtx(r.Context(), "Workflow run retried")))
	return nil
}
