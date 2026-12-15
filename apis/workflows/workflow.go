package workflows

import (
	"errors"
	"strconv"
	"strings"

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

const (
	create_workflow    = "create_workflow"
	update_workflow    = "update_workflow"
	delete_workflow    = "delete_workflow"
	run_workflow       = "run_workflow"
	retry_workflow_run = "retry_workflow_run"
)

type saveWorkflowReqBody struct {
	ID            uuid.UUID                        `json:"id"`
	Name          string                           `json:"name" validate:"required"`
	Description   string                           `json:"description"`
	Enabled       bool                             `json:"enabled"`
	TriggerType   string                           `json:"trigger_type" validate:"required"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
	Graph         repository.WorkflowGraph         `json:"graph"`
}

type testWorkflowReqBody struct {
	TriggerType    string                           `json:"trigger_type"`
	TriggerConfig  repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions     repository.WorkflowConditionSet  `json:"conditions"`
	Actions        repository.WorkflowActionList    `json:"actions"`
	Graph          repository.WorkflowGraph         `json:"graph"`
	TriggerPayload repository.WorkflowTriggerConfig `json:"trigger_payload"`
}

func (req *saveWorkflowReqBody) normalize() {
	req.Name = strings.TrimSpace(req.Name)
	if req.Conditions.Match == "" {
		req.Conditions.Match = "all"
	}
	if req.Conditions.Groups == nil {
		req.Conditions.Groups = []repository.WorkflowConditionGroup{}
	}
	if req.TriggerConfig == nil {
		req.TriggerConfig = repository.WorkflowTriggerConfig{}
	}
	for i := range req.Conditions.Groups {
		if req.Conditions.Groups[i].Match == "" {
			req.Conditions.Groups[i].Match = "all"
		}
	}
}

func (req saveWorkflowReqBody) validate() error {
	if req.Name == "" {
		return errors.New("name is required")
	}
	if !req.Graph.IsEmpty() {
		if len(req.Actions) > 0 {
			return errors.New("a workflow uses actions or a graph, not both")
		}
		return workflow.ValidateGraphWorkflow(req.TriggerType, req.TriggerConfig, req.Conditions, req.Graph)
	}
	return workflow.ValidateWorkflow(req.TriggerType, req.TriggerConfig, req.Conditions, req.Actions)
}

func listWorkflows(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	paginationRes := utils.PaginationResponse[contracts.Workflow]{}
	if err := paginationRes.ParseQuery(ctx, 50); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	params := repository.ListWorkflowsParams{
		WorkspaceID: workspaceId,
		PageOffset:  (paginationRes.Page - 1) * paginationRes.Limit,
		PageLimit:   paginationRes.Limit,
	}
	if raw := strings.TrimSpace(ctx.Query("enabled")); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
		}
		params.Enabled = &enabled
	}
	if raw := strings.TrimSpace(ctx.Query("trigger_type")); raw != "" {
		params.TriggerType = &raw
	}
	if raw := strings.TrimSpace(ctx.Query("search")); raw != "" {
		params.Search = &raw
	}

	workflows, err := queries.ListWorkflows(ctx.Context(), params)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	total, err := queries.CountWorkflows(ctx.Context(), repository.CountWorkflowsParams{
		WorkspaceID: params.WorkspaceID,
		Enabled:     params.Enabled,
		TriggerType: params.TriggerType,
		Search:      params.Search,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkflowsFromModels(workflows)
	paginationRes.TotalDocs = total
	paginationRes.BuildPaginationResponse()
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Workflows fetched successfully")))
}

func getWorkflowMeta(ctx *fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowMeta{
		Triggers:  workflow.TriggerTypes,
		Actions:   workflow.ActionTypes,
		Operators: repository.ConditionOperators,
	}, i18n.ToLocalString(ctx, "Workflow meta fetched successfully")))
}

func getWorkflow(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	workflowId, err := utils.StringToUuid(ctx.Params("workflowId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	wf, err := repository.New(pgConn).GetWorkflowById(ctx.Context(), repository.GetWorkflowByIdParams{ID: workflowId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow not found"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowFromModel(wf), i18n.ToLocalString(ctx, "Workflow fetched successfully")))
}

func createWorkflow(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := saveWorkflowReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	reqBody.normalize()
	if err := reqBody.validate(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	created, err := repository.New(pgConn).CreateWorkflow(ctx.Context(), repository.CreateWorkflowParams{
		ID:            id,
		WorkspaceID:   workspaceId,
		Name:          reqBody.Name,
		Description:   reqBody.Description,
		Enabled:       reqBody.Enabled,
		TriggerType:   reqBody.TriggerType,
		TriggerConfig: reqBody.TriggerConfig,
		Conditions:    reqBody.Conditions,
		Actions:       reqBody.Actions,
		Graph:         reqBody.Graph,
		CreatedByID:   userId,
	})
	if err != nil {
		go utils.LogError(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": created.ID.String(), "workflow_name": created.Name,
	})
	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(contracts.WorkflowFromModel(created), i18n.ToLocalString(ctx, "Workflow created successfully")))
}

func updateWorkflow(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)

	reqBody := saveWorkflowReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if reqBody.ID == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}
	reqBody.normalize()
	if err := reqBody.validate(); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetWorkflowById(ctx.Context(), repository.GetWorkflowByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow not found"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := queries.UpdateWorkflow(ctx.Context(), repository.UpdateWorkflowParams{
		ID:            reqBody.ID,
		WorkspaceID:   workspaceId,
		Name:          reqBody.Name,
		Description:   reqBody.Description,
		Enabled:       reqBody.Enabled,
		TriggerType:   reqBody.TriggerType,
		TriggerConfig: reqBody.TriggerConfig,
		Conditions:    reqBody.Conditions,
		Actions:       reqBody.Actions,
		Graph:         reqBody.Graph,
		UpdatedByID:   pgtype.UUID{Bytes: userId, Valid: true},
	}); err != nil {
		go utils.LogError(update_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(update_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": reqBody.ID.String(), "workflow_name": reqBody.Name,
	})
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Workflow updated successfully")))
}

func deleteWorkflow(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	workflowId, err := utils.StringToUuid(ctx.Params("workflowId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteWorkflow(ctx.Context(), repository.DeleteWorkflowParams{ID: workflowId, WorkspaceID: workspaceId}); err != nil {
		go utils.LogError(delete_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(delete_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"workflow_id": workflowId.String()})
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Workflow deleted successfully")))
}

func runWorkflow(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	userEmail := utils.GetUserEmailFromCtx(ctx)
	workflowId, err := utils.StringToUuid(ctx.Params("workflowId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	wf, err := queries.GetWorkflowById(ctx.Context(), repository.GetWorkflowByIdParams{ID: workflowId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow not found"))
	}

	run, err := workflow.RunNow(ctx.Context(), queries, wf, userId)
	if err != nil {
		go utils.LogError(run_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if run == nil {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Too many runs, try again in a minute"))
	}

	go utils.LogInfo(run_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": wf.ID.String(), "run_id": run.ID.String(),
	})
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowRunFromModel(*run), i18n.ToLocalString(ctx, "Workflow run started")))
}

func testWorkflow(ctx *fiber.Ctx) error {
	reqBody := testWorkflowReqBody{}
	if err := ctx.BodyParser(&reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "invalid data provided"))
	}
	if reqBody.Conditions.Match == "" {
		reqBody.Conditions.Match = "all"
	}

	if err := workflow.ValidateWorkflow(reqBody.TriggerType, reqBody.TriggerConfig, reqBody.Conditions, reqBody.Actions); err != nil {
		if reqBody.Graph.IsEmpty() {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
	}
	if !reqBody.Graph.IsEmpty() {
		if err := workflow.ValidateGraphWorkflow(reqBody.TriggerType, reqBody.TriggerConfig, reqBody.Conditions, reqBody.Graph); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
	}

	wf := repository.Workflow{
		TriggerType:   reqBody.TriggerType,
		TriggerConfig: reqBody.TriggerConfig,
		Conditions:    reqBody.Conditions,
		Actions:       reqBody.Actions,
		Graph:         reqBody.Graph,
	}
	result := workflow.TestWorkflow(wf, reqBody.TriggerPayload)
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(testResultContract(result), i18n.ToLocalString(ctx, "Test run finished")))
}

func testResultContract(result workflow.TestRunResult) contracts.WorkflowTestResult {
	out := contracts.WorkflowTestResult{ConditionsMatched: result.ConditionsMatched}
	if result.FailedConditions != nil {
		out.FailedConditions = make([]contracts.WorkflowTestConditionCheck, 0, len(result.FailedConditions))
	}
	for _, check := range result.FailedConditions {
		out.FailedConditions = append(out.FailedConditions, contracts.WorkflowTestConditionCheck{
			Field: check.Field, Operator: check.Operator, Expected: check.Expected, Actual: check.Actual, Exists: check.Exists,
		})
	}
	if result.Actions != nil {
		out.Actions = make([]contracts.WorkflowTestAction, 0, len(result.Actions))
	}
	for _, action := range result.Actions {
		out.Actions = append(out.Actions, contracts.WorkflowTestAction{
			Type: action.Type, Status: action.Status, Config: action.Config, Note: action.Note,
		})
	}
	return out
}
