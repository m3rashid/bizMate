package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"
	"bizMate/workflow"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func definitionFromReq(req contracts.WorkflowDefinitionReqBody) repository.WorkflowDefinition {
	return repository.WorkflowDefinition{
		TriggerType:   req.TriggerType,
		TriggerConfig: req.TriggerConfig,
		Conditions:    req.Conditions,
		Actions:       req.Actions,
		Graph:         req.Graph,
	}
}

func validateDefinition(definition repository.WorkflowDefinition) error {
	if !definition.Graph.IsEmpty() {
		if len(definition.Actions) > 0 {
			return errors.New("a workflow uses actions or a graph, not both")
		}
		return workflow.ValidateGraphWorkflow(definition.TriggerType, definition.TriggerConfig, definition.Conditions, definition.Graph)
	}
	return workflow.ValidateWorkflow(definition.TriggerType, definition.TriggerConfig, definition.Conditions, definition.Actions)
}

// saveWorkflowDraft stores an unpublished definition; the engine ignores it.
func saveWorkflowDraft(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	workflowId, err := shared.StringToUuid(r.PathValue("workflowId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}
	reqBody := contracts.WorkflowDefinitionReqBody{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "invalid data provided"))
	}
	definition := definitionFromReq(reqBody)
	if err := validateDefinition(definition); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetWorkflowById(r.Context(), repository.GetWorkflowByIdParams{ID: workflowId, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Workflow not found"))
	}
	if err := queries.SaveWorkflowDraft(r.Context(), repository.SaveWorkflowDraftParams{
		Draft: definition, UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true}, ID: workflowId, WorkspaceID: workspaceId,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowDefinitionFromModel(definition), i18n.ToLocalStringCtx(r.Context(), "Workflow draft saved")))
	return nil
}

// publishWorkflow copies the draft (or live definition when empty) into the live workflow and snapshots a version.
func publishWorkflow(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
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
	definition := wf.Draft
	if definition.IsEmpty() {
		definition = repository.WorkflowDefinition{
			TriggerType: wf.TriggerType, TriggerConfig: wf.TriggerConfig,
			Conditions: wf.Conditions, Actions: wf.Actions, Graph: wf.Graph,
		}
	}

	version, err := applyDefinition(r.Context(), queries, pgConn, wf, definition, userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowVersionFromModel(version), i18n.ToLocalStringCtx(r.Context(), "Workflow published")))
	return nil
}

// rollbackWorkflowVersion republishes an old version, appending a new version instead of rewriting history.
func rollbackWorkflowVersion(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	workflowId, err := shared.StringToUuid(r.PathValue("workflowId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}
	versionId, err := shared.StringToUuid(r.PathValue("versionId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid version"))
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
	version, err := queries.GetWorkflowVersion(r.Context(), repository.GetWorkflowVersionParams{ID: versionId, WorkspaceID: workspaceId})
	if err != nil || version.WorkflowID != workflowId {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Invalid version"))
	}

	published, err := applyDefinition(r.Context(), queries, pgConn, wf, version.Definition, userId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowVersionFromModel(published), i18n.ToLocalStringCtx(r.Context(), "Workflow version rolled back")))
	return nil
}

func listWorkflowVersions(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	workflowId, err := shared.StringToUuid(r.PathValue("workflowId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	versions, err := repository.New(pgConn).ListWorkflowVersions(r.Context(), repository.ListWorkflowVersionsParams{WorkflowID: workflowId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.WorkflowVersionsFromModels(versions), i18n.ToLocalStringCtx(r.Context(), "Workflow versions fetched successfully")))
	return nil
}

// applyDefinition writes the definition live, snapshots it and clears the draft, all in one transaction.
func applyDefinition(ctx context.Context, queries *repository.Queries, pgConn *pgxpool.Pool, wf repository.Workflow, definition repository.WorkflowDefinition, userId uuid.UUID) (repository.WorkflowVersion, error) {
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return repository.WorkflowVersion{}, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	if err := txQueries.UpdateWorkflow(ctx, repository.UpdateWorkflowParams{
		ID:            wf.ID,
		WorkspaceID:   wf.WorkspaceID,
		Name:          wf.Name,
		Description:   wf.Description,
		Enabled:       wf.Enabled,
		TriggerType:   definition.TriggerType,
		TriggerConfig: definition.TriggerConfig,
		Conditions:    definition.Conditions,
		Actions:       definition.Actions,
		Graph:         definition.Graph,
		UpdatedByID:   pgtype.UUID{Bytes: userId, Valid: true},
	}); err != nil {
		return repository.WorkflowVersion{}, err
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.WorkflowVersion{}, err
	}
	version, err := txQueries.CreateWorkflowVersion(ctx, repository.CreateWorkflowVersionParams{
		ID: id, WorkflowID: wf.ID, WorkspaceID: wf.WorkspaceID, Definition: definition, CreatedByID: userId,
	})
	if err != nil {
		return repository.WorkflowVersion{}, err
	}
	if err := txQueries.ClearWorkflowDraft(ctx, repository.ClearWorkflowDraftParams{ID: wf.ID, WorkspaceID: wf.WorkspaceID}); err != nil {
		return repository.WorkflowVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return repository.WorkflowVersion{}, err
	}
	return version, nil
}
