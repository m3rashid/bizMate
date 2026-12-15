package workflows

import (
	"errors"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func listRuns(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	paginationRes := utils.PaginationResponse[contracts.WorkflowRunListItem]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	params := repository.ListWorkflowRunsParams{
		WorkspaceID: workspaceId,
		PageOffset:  (paginationRes.CurrentPage - 1) * paginationRes.Limit,
		PageLimit:   paginationRes.Limit,
	}
	if raw := ctx.Query("workflow_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
		}
		params.WorkflowID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if raw := ctx.Query("status"); raw != "" {
		params.Status = &raw
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	runs, err := queries.ListWorkflowRuns(ctx.Context(), params)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	total, err := queries.CountWorkflowRuns(ctx.Context(), repository.CountWorkflowRunsParams{
		WorkspaceID: params.WorkspaceID,
		WorkflowID:  params.WorkflowID,
		Status:      params.Status,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkflowRunListItemsFromRows(runs)
	paginationRes.TotalDocs = total
	paginationRes.BuildPaginationResponse()
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Workflow runs fetched successfully")))
}

func getRun(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	runId, err := utils.StringToUuid(ctx.Params("runId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	run, err := repository.New(pgConn).GetWorkflowRunById(ctx.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow run not found"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowRunFromModel(run), i18n.ToLocalString(ctx, "Workflow run fetched successfully")))
}

func listRunNodes(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	runId, err := utils.StringToUuid(ctx.Params("runId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	// scoping through the run keeps the node list tenant-safe
	if _, err := queries.GetWorkflowRunById(ctx.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow run not found"))
	}
	nodes, err := queries.ListWorkflowRunNodes(ctx.Context(), runId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowRunNodesFromModels(nodes), i18n.ToLocalString(ctx, "Workflow nodes fetched successfully")))
}

func retryRunNode(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	runId, err := utils.StringToUuid(ctx.Params("runId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	run, err := queries.GetWorkflowRunById(ctx.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow run not found"))
	}
	if run.GraphSnapshot.IsEmpty() {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Only graph runs have nodes"))
	}
	if !utils.Env.WorkflowQueueEnabled {
		return fiber.NewError(fiber.StatusServiceUnavailable, i18n.ToLocalString(ctx, "The workflow worker is not enabled"))
	}
	nodeId := ctx.Params("nodeId")

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)
	node, err := txQueries.ResetWorkflowRunNode(ctx.Context(), repository.ResetWorkflowRunNodeParams{RunID: runId, NodeID: nodeId})
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "This node cannot be retried"))
	}
	if err := txQueries.ReopenWorkflowRun(ctx.Context(), repository.ReopenWorkflowRunParams{ID: runId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := workflow.EnqueueNode(runId, workspaceId, nodeId); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, i18n.ToLocalString(ctx, "Could not queue the node"))
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowRunNodeFromModel(node), i18n.ToLocalString(ctx, "Workflow node retried")))
}

func cancelRun(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	runId, err := utils.StringToUuid(ctx.Params("runId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.New(pgConn).RequestCancelWorkflowRun(ctx.Context(), repository.RequestCancelWorkflowRunParams{ID: runId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Workflow run canceled")))
}

func retryRun(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	runId, err := utils.StringToUuid(ctx.Params("runId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Run ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	run, err := queries.GetWorkflowRunById(ctx.Context(), repository.GetWorkflowRunByIdParams{ID: runId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow run not found"))
	}
	if run.Status == workflow.RunStatusQueued || run.Status == workflow.RunStatusRunning || run.Status == workflow.RunStatusWaiting {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Only finished runs can be retried"))
	}
	wf, err := queries.GetWorkflowById(ctx.Context(), repository.GetWorkflowByIdParams{ID: run.WorkflowID, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow not found"))
	}

	retried, err := workflow.RetryRun(ctx.Context(), queries, wf, run)
	if err != nil || retried == nil {
		go utils.LogError(retry_workflow_run, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": "could not retry run", "run_id": run.ID.String()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(retry_workflow_run, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": wf.ID.String(), "run_id": retried.ID.String(), "retry_of": run.ID.String(),
	})
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowRunFromModel(*retried), i18n.ToLocalString(ctx, "Workflow run retried")))
}
