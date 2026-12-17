package workflows

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"
	"bizMate/shared"
	"bizMate/workflow"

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

func normalizeSaveWorkflow(req *contracts.SaveWorkflowReqBody) {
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

func validateSaveWorkflow(req contracts.SaveWorkflowReqBody) error {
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

func listWorkflows(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	page, limit := httpx.ParsePagination(r, 50)
	paginationRes := httpx.PaginationResponse[contracts.Workflow]{}
	paginationRes.Page = page
	paginationRes.Limit = limit

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	params := repository.ListWorkflowsParams{
		WorkspaceID: workspaceId,
		PageOffset:  (paginationRes.Page - 1) * paginationRes.Limit,
		PageLimit:   paginationRes.Limit,
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("enabled")); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
		}
		params.Enabled = &enabled
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("trigger_type")); raw != "" {
		params.TriggerType = &raw
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("search")); raw != "" {
		params.Search = &raw
	}

	workflows, err := queries.ListWorkflows(r.Context(), params)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	total, err := queries.CountWorkflows(r.Context(), repository.CountWorkflowsParams{
		WorkspaceID: params.WorkspaceID,
		Enabled:     params.Enabled,
		TriggerType: params.TriggerType,
		Search:      params.Search,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.WorkflowsFromModels(workflows)
	paginationRes.TotalDocs = total
	paginationRes.BuildPaginationResponse()
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Workflows fetched successfully")))
	return nil
}

func getWorkflowMeta(w http.ResponseWriter, r *http.Request) error {
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowMeta{
		Triggers:  workflow.TriggerTypes,
		Actions:   workflow.ActionTypes,
		Operators: repository.ConditionOperators,
	}, i18n.ToLocalStringCtx(r.Context(), "Workflow meta fetched successfully")))
	return nil
}

func getWorkflow(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	workflowId, err := shared.StringToUuid(r.PathValue("workflowId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	wf, err := repository.New(pgConn).GetWorkflowById(r.Context(), repository.GetWorkflowByIdParams{ID: workflowId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow not found"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowFromModel(wf), i18n.ToLocalStringCtx(r.Context(), "Workflow fetched successfully")))
	return nil
}

func createWorkflow(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.SaveWorkflowReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	normalizeSaveWorkflow(&reqBody)
	if err := validateSaveWorkflow(reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	created, err := repository.New(pgConn).CreateWorkflow(r.Context(), repository.CreateWorkflowParams{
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
		go jobs.LogError(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(create_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": created.ID.String(), "workflow_name": created.Name,
	})
	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(contracts.WorkflowFromModel(created), i18n.ToLocalStringCtx(r.Context(), "Workflow created successfully")))
	return nil
}

func updateWorkflow(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())

	reqBody := contracts.SaveWorkflowReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.ID == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}
	normalizeSaveWorkflow(&reqBody)
	if err := validateSaveWorkflow(reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetWorkflowById(r.Context(), repository.GetWorkflowByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow not found"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := queries.UpdateWorkflow(r.Context(), repository.UpdateWorkflowParams{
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
		go jobs.LogError(update_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(update_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": reqBody.ID.String(), "workflow_name": reqBody.Name,
	})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Workflow updated successfully")))
	return nil
}

func deleteWorkflow(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	workflowId, err := shared.StringToUuid(r.PathValue("workflowId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteWorkflow(r.Context(), repository.DeleteWorkflowParams{ID: workflowId, WorkspaceID: workspaceId}); err != nil {
		go jobs.LogError(delete_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(delete_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"workflow_id": workflowId.String()})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Workflow deleted successfully")))
	return nil
}

func runWorkflow(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := authn.UserEmailFromContext(r.Context())
	workflowId, err := shared.StringToUuid(r.PathValue("workflowId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	wf, err := queries.GetWorkflowById(r.Context(), repository.GetWorkflowByIdParams{ID: workflowId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow not found"))
	}

	run, err := workflow.RunNow(r.Context(), queries, wf, userId)
	if err != nil {
		go jobs.LogError(run_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
		return httpx.NewError(http.StatusInternalServerError)
	}
	if run == nil {
		return httpx.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many runs, try again in a minute"))
	}

	go jobs.LogInfo(run_workflow, userEmail, workspaceId, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": wf.ID.String(), "run_id": run.ID.String(),
	})
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowRunFromModel(*run), i18n.ToLocalStringCtx(r.Context(), "Workflow run started")))
	return nil
}

func testWorkflow(w http.ResponseWriter, r *http.Request) error {
	reqBody := contracts.TestWorkflowReqBody{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "invalid data provided"))
	}
	if reqBody.Conditions.Match == "" {
		reqBody.Conditions.Match = "all"
	}

	if err := workflow.ValidateWorkflow(reqBody.TriggerType, reqBody.TriggerConfig, reqBody.Conditions, reqBody.Actions); err != nil {
		if reqBody.Graph.IsEmpty() {
			return httpx.NewError(http.StatusBadRequest, err.Error())
		}
	}
	if !reqBody.Graph.IsEmpty() {
		if err := workflow.ValidateGraphWorkflow(reqBody.TriggerType, reqBody.TriggerConfig, reqBody.Conditions, reqBody.Graph); err != nil {
			return httpx.NewError(http.StatusBadRequest, err.Error())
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
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(testResultContract(result), i18n.ToLocalStringCtx(r.Context(), "Test run finished")))
	return nil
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
