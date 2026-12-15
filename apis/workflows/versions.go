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
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type workflowDefinitionReqBody struct {
	TriggerType   string                           `json:"trigger_type"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
	Graph         repository.WorkflowGraph         `json:"graph"`
}

func (req workflowDefinitionReqBody) definition() repository.WorkflowDefinition {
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
func saveWorkflowDraft(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	workflowId, err := utils.StringToUuid(ctx.Params("workflowId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}
	reqBody := workflowDefinitionReqBody{}
	if err := ctx.BodyParser(&reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "invalid data provided"))
	}
	definition := reqBody.definition()
	if err := validateDefinition(definition); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetWorkflowById(ctx.Context(), repository.GetWorkflowByIdParams{ID: workflowId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Workflow not found"))
	}
	if err := queries.SaveWorkflowDraft(ctx.Context(), repository.SaveWorkflowDraftParams{
		Draft: definition, UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true}, ID: workflowId, WorkspaceID: workspaceId,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowDefinitionFromModel(definition), i18n.ToLocalString(ctx, "Workflow draft saved")))
}

// publishWorkflow copies the draft (or the live definition when there is none)
// into the live workflow and snapshots it as a version.
func publishWorkflow(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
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
	definition := wf.Draft
	if definition.IsEmpty() {
		definition = repository.WorkflowDefinition{
			TriggerType: wf.TriggerType, TriggerConfig: wf.TriggerConfig,
			Conditions: wf.Conditions, Actions: wf.Actions, Graph: wf.Graph,
		}
	}

	version, err := applyDefinition(ctx, queries, pgConn, wf, definition, userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowVersionFromModel(version), i18n.ToLocalString(ctx, "Workflow published")))
}

// rollbackWorkflowVersion republishes an old version, appending a new version
// instead of rewriting history.
func rollbackWorkflowVersion(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	workflowId, err := utils.StringToUuid(ctx.Params("workflowId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}
	versionId, err := utils.StringToUuid(ctx.Params("versionId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid version"))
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
	version, err := queries.GetWorkflowVersion(ctx.Context(), repository.GetWorkflowVersionParams{ID: versionId, WorkspaceID: workspaceId})
	if err != nil || version.WorkflowID != workflowId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Invalid version"))
	}

	published, err := applyDefinition(ctx, queries, pgConn, wf, version.Definition, userId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowVersionFromModel(published), i18n.ToLocalString(ctx, "Workflow version rolled back")))
}

func listWorkflowVersions(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	workflowId, err := utils.StringToUuid(ctx.Params("workflowId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	versions, err := repository.New(pgConn).ListWorkflowVersions(ctx.Context(), repository.ListWorkflowVersionsParams{WorkflowID: workflowId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(contracts.WorkflowVersionsFromModels(versions), i18n.ToLocalString(ctx, "Workflow versions fetched successfully")))
}

// applyDefinition writes the definition to the live workflow, snapshots it and
// clears the draft, all in one transaction.
func applyDefinition(ctx *fiber.Ctx, queries *repository.Queries, pgConn *pgxpool.Pool, wf repository.Workflow, definition repository.WorkflowDefinition, userId uuid.UUID) (repository.WorkflowVersion, error) {
	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return repository.WorkflowVersion{}, err
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.UpdateWorkflow(ctx.Context(), repository.UpdateWorkflowParams{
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
	id, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.WorkflowVersion{}, err
	}
	version, err := txQueries.CreateWorkflowVersion(ctx.Context(), repository.CreateWorkflowVersionParams{
		ID: id, WorkflowID: wf.ID, WorkspaceID: wf.WorkspaceID, Definition: definition, CreatedByID: userId,
	})
	if err != nil {
		return repository.WorkflowVersion{}, err
	}
	if err := txQueries.ClearWorkflowDraft(ctx.Context(), repository.ClearWorkflowDraftParams{ID: wf.ID, WorkspaceID: wf.WorkspaceID}); err != nil {
		return repository.WorkflowVersion{}, err
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return repository.WorkflowVersion{}, err
	}
	return version, nil
}
