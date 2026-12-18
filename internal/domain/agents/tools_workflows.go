package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Workflow tools mirror the HTTP workflow routes; the definition rules stay in the
// workflow domain, shared by both transports.

func normalizeWorkflowSave(in *contracts.SaveWorkflowReqBody) error {
	in.Name = strings.TrimSpace(in.Name)
	workflow.NormalizeDefinition(&in.TriggerConfig, &in.Conditions)
	if err := workflow.ValidateDefinition(in.Name, in.TriggerType, in.TriggerConfig, in.Conditions, in.Actions, in.Graph); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidInput, err.Error())
	}
	return nil
}

func createWorkflowTool() Tool {
	return NewQueriesTool("workflows.create", func(ctx context.Context, env ToolEnv, in contracts.SaveWorkflowReqBody) (map[string]string, error) {
		if err := normalizeWorkflowSave(&in); err != nil {
			return nil, err
		}
		id := env.ObjectID
		if id == uuid.Nil {
			generated, err := shared.GenerateUuidV7()
			if err != nil {
				return nil, err
			}
			id = generated
		}
		if _, err := env.Queries.CreateWorkflow(ctx, repository.CreateWorkflowParams{
			ID:            id,
			WorkspaceID:   env.Actor.WorkspaceID,
			Name:          in.Name,
			Description:   in.Description,
			Enabled:       in.Enabled,
			TriggerType:   in.TriggerType,
			TriggerConfig: in.TriggerConfig,
			Conditions:    in.Conditions,
			Actions:       in.Actions,
			Graph:         in.Graph,
			CreatedByID:   env.Actor.UserID,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[contracts.SaveWorkflowReqBody, map[string]string]{
		Description: "Create an automation (workflow) with a trigger, conditions and actions or a graph. The change is proposed and needs approval unless the agent may act within scope.",
		Schema:      workflowSaveSchema(false),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelCreate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Created workflow " + out["id"] },
		Link:        func(_ contracts.SaveWorkflowReqBody, out map[string]string) string { return "/workflows/" + out["id"] },
	})
}

func updateWorkflowTool() Tool {
	return NewQueriesTool("workflows.update", func(ctx context.Context, env ToolEnv, in contracts.SaveWorkflowReqBody) (map[string]string, error) {
		if in.ID == uuid.Nil {
			return nil, ErrInvalidInput
		}
		if _, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: in.ID, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
			return nil, err
		}
		if err := normalizeWorkflowSave(&in); err != nil {
			return nil, err
		}
		if err := env.Queries.UpdateWorkflow(ctx, repository.UpdateWorkflowParams{
			ID:            in.ID,
			WorkspaceID:   env.Actor.WorkspaceID,
			Name:          in.Name,
			Description:   in.Description,
			Enabled:       in.Enabled,
			TriggerType:   in.TriggerType,
			TriggerConfig: in.TriggerConfig,
			Conditions:    in.Conditions,
			Actions:       in.Actions,
			Graph:         in.Graph,
			UpdatedByID:   pgtype.UUID{Bytes: env.Actor.UserID, Valid: true},
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": in.ID.String()}, nil
	}, ToolOptions[contracts.SaveWorkflowReqBody, map[string]string]{
		Description: "Replace an automation's definition (name, trigger, conditions, actions or graph, enabled state).",
		Schema:      workflowSaveSchema(true),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Updated workflow " + out["id"] },
		Link:        func(_ contracts.SaveWorkflowReqBody, out map[string]string) string { return "/workflows/" + out["id"] },
	})
}

func deleteWorkflowTool() Tool {
	return NewQueriesTool("workflows.delete", func(ctx context.Context, env ToolEnv, in getWorkflowInput) (map[string]string, error) {
		id, err := parseUuidArg(in.ID)
		if err != nil {
			return nil, err
		}
		if _, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
			return nil, err
		}
		if err := env.Queries.DeleteWorkflow(ctx, repository.DeleteWorkflowParams{ID: id, WorkspaceID: env.Actor.WorkspaceID}); err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[getWorkflowInput, map[string]string]{
		Description: "Delete an automation. Requires approval.",
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Deleted workflow " + out["id"] },
	})
}

func runWorkflowTool() Tool {
	return NewQueriesTool("workflows.run", func(ctx context.Context, env ToolEnv, in getWorkflowInput) (map[string]string, error) {
		id, err := parseUuidArg(in.ID)
		if err != nil {
			return nil, err
		}
		wf, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
		if err != nil {
			return nil, err
		}
		run, err := workflow.RunNow(ctx, env.Queries, wf, env.Actor.UserID)
		if err != nil {
			return nil, err
		}
		if run == nil {
			return nil, fmt.Errorf("%w: too many runs, try again in a minute", ErrInvalidInput)
		}
		return map[string]string{"id": run.ID.String()}, nil
	}, ToolOptions[getWorkflowInput, map[string]string]{
		Description: "Run a workflow now with its configured trigger payload. Requires approval: actions may reach outside the workspace.",
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(out map[string]string) string { return "Started workflow run " + out["id"] },
		Link:        func(in getWorkflowInput, _ map[string]string) string { return "/workflows/" + in.ID },
	})
}

func testWorkflowTool() Tool {
	return NewQueriesTool("workflows.test", func(ctx context.Context, env ToolEnv, in contracts.TestWorkflowReqBody) (workflow.TestRunResult, error) {
		if in.Conditions.Match == "" {
			in.Conditions.Match = "all"
		}
		if err := workflow.ValidateWorkflow(in.TriggerType, in.TriggerConfig, in.Conditions, in.Actions); err != nil {
			if in.Graph.IsEmpty() {
				return workflow.TestRunResult{}, fmt.Errorf("%w: %s", ErrInvalidInput, err.Error())
			}
		}
		if !in.Graph.IsEmpty() {
			if err := workflow.ValidateGraphWorkflow(in.TriggerType, in.TriggerConfig, in.Conditions, in.Graph); err != nil {
				return workflow.TestRunResult{}, fmt.Errorf("%w: %s", ErrInvalidInput, err.Error())
			}
		}
		return workflow.TestWorkflow(repository.Workflow{
			TriggerType:   in.TriggerType,
			TriggerConfig: in.TriggerConfig,
			Conditions:    in.Conditions,
			Actions:       in.Actions,
			Graph:         in.Graph,
		}, in.TriggerPayload), nil
	}, ToolOptions[contracts.TestWorkflowReqBody, workflow.TestRunResult]{
		Description: "Dry-run a workflow definition against a trigger payload and report which conditions matched and what actions would do.",
		Schema:      json.RawMessage(`{"type":"object","required":["trigger_type"],"properties":{"trigger_type":{"type":"string"},"trigger_config":{"type":"object"},"conditions":{"type":"object"},"actions":{"type":"array"},"graph":{"type":"object"},"trigger_payload":{"type":"object"}}}`),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskRead,
		MCPTier:     MCPTierDraft,
		Summary: func(result workflow.TestRunResult) string {
			return fmt.Sprintf("Test finished: conditions matched = %t, %d actions.", result.ConditionsMatched, len(result.Actions))
		},
	})
}

func workflowSaveSchema(withID bool) json.RawMessage {
	id := ""
	required := `"name","trigger_type"`
	if withID {
		id = `"id":{"type":"string"},`
		required = `"id","name","trigger_type"`
	}
	return json.RawMessage(`{"type":"object","required":[` + required + `],"properties":{` + id + `
		"name":{"type":"string"},
		"description":{"type":"string"},
		"enabled":{"type":"boolean"},
		"trigger_type":{"type":"string"},
		"trigger_config":{"type":"object"},
		"conditions":{"type":"object"},
		"actions":{"type":"array"},
		"graph":{"type":"object"}
	}}`)
}

// WorkflowWriteTools are the workflow writes a human has in the app.
func WorkflowWriteTools() []Tool {
	return []Tool{
		createWorkflowTool(),
		updateWorkflowTool(),
		deleteWorkflowTool(),
		runWorkflowTool(),
		testWorkflowTool(),
	}
}
