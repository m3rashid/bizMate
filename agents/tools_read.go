package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bizMate/repository"
	"bizMate/services/tasks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultToolLimit = 20
	maxToolLimit     = 50
)

func clampLimit(limit int) int32 {
	if limit <= 0 {
		return defaultToolLimit
	}
	if limit > maxToolLimit {
		return maxToolLimit
	}
	return int32(limit)
}

func optionalString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func decodeInput(input json.RawMessage, target interface{}) error {
	if len(input) == 0 {
		return nil
	}
	if err := json.Unmarshal(input, target); err != nil {
		return ErrInvalidInput
	}
	return nil
}

// ReadTools are the v1 read-only capabilities. They are exposed to the
// internal runtime and to MCP clients at the read tier.
func ReadTools() []Tool {
	return []Tool{
		getTaskTool(),
		listTasksTool(),
		listProjectsTool(),
		getProjectTool(),
		listWorkflowsTool(),
		getWorkflowTool(),
		listWorkspaceMembersTool(),
	}
}

func getTaskTool() Tool {
	return NewTool("tasks.get", tasks.Get, ToolOptions[tasks.GetInput, repository.Task]{
		Description: "Read one task by id.",
		Schema:      json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Summary:     func(task repository.Task) string { return "Task: " + task.Title },
	})
}

type listTasksInput struct {
	Status    string `json:"status"`
	ProjectID string `json:"project_id"`
	Search    string `json:"search"`
	Limit     int    `json:"limit"`
}

func listTasksTool() Tool {
	return Tool{
		Name:        "tasks.list",
		Description: "List tasks in the workspace, optionally filtered by status, project or search text.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"status":{"type":"string","description":"Task status filter"},"project_id":{"type":"string","description":"Project UUID"},"search":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listTasksInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}

			params := repository.ListTasksParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Status:      optionalString(in.Status),
				Search:      optionalString(in.Search),
				PageLimit:   clampLimit(in.Limit),
				PageOffset:  0,
			}
			if in.ProjectID != "" {
				projectID, err := uuid.Parse(in.ProjectID)
				if err != nil {
					return ToolResult{}, ErrInvalidInput
				}
				params.ProjectID = pgtype.UUID{Bytes: projectID, Valid: true}
			}

			tasks, err := env.Queries.ListTasks(ctx, params)
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d tasks.", len(tasks)), Data: tasks}, nil
		},
	}
}

func getProjectTool() Tool {
	return Tool{
		Name:        "projects.get",
		Description: "Read one project by id.",
		InputSchema: json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`),
		ObjectType:  repository.ProjectObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in struct {
				ID string `json:"id"`
			}
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			id, err := uuid.Parse(in.ID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			project, err := env.Queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: "Project: " + project.Name, Data: project}, nil
		},
	}
}

type listProjectsInput struct {
	Status string `json:"status"`
	Search string `json:"search"`
	Limit  int    `json:"limit"`
}

func listProjectsTool() Tool {
	return Tool{
		Name:        "projects.list",
		Description: "List projects in the workspace, optionally filtered by status or search text.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"status":{"type":"string"},"search":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.ProjectObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listProjectsInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}

			projects, err := env.Queries.ListProjects(ctx, repository.ListProjectsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Status:      optionalString(in.Status),
				Search:      optionalString(in.Search),
				PageOffset:  0,
				PageLimit:   clampLimit(in.Limit),
			})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d projects.", len(projects)), Data: projects}, nil
		},
	}
}

func getWorkflowTool() Tool {
	return Tool{
		Name:        "workflows.get",
		Description: "Read one workflow (automation) by id, including its trigger and actions.",
		InputSchema: json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in struct {
				ID string `json:"id"`
			}
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			id, err := uuid.Parse(in.ID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			workflowRow, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: "Workflow: " + workflowRow.Name, Data: workflowRow}, nil
		},
	}
}

type listWorkflowsInput struct {
	Enabled *bool  `json:"enabled"`
	Search  string `json:"search"`
	Limit   int    `json:"limit"`
}

func listWorkflowsTool() Tool {
	return Tool{
		Name:        "workflows.list",
		Description: "List automations (workflows) in the workspace with their trigger and enabled state.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"enabled":{"type":"boolean"},"search":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listWorkflowsInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}

			workflows, err := env.Queries.ListWorkflows(ctx, repository.ListWorkflowsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Enabled:     in.Enabled,
				Search:      optionalString(in.Search),
				PageOffset:  0,
				PageLimit:   clampLimit(in.Limit),
			})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d workflows.", len(workflows)), Data: workflows}, nil
		},
	}
}

func listWorkspaceMembersTool() Tool {
	return Tool{
		Name:        "workspace.members",
		Description: "List the people in the workspace.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, _ json.RawMessage) (ToolResult, error) {
			members, err := env.Queries.ListWorkspaceMembers(ctx, env.Actor.WorkspaceID)
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d members.", len(members)), Data: members}, nil
		},
	}
}
