package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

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
		listWorkflowRunsTool(),
		getWorkflowTool(),
		listFormsTool(),
		getFormTool(),
		listFormResponsesTool(),
		listWorkspaceMembersTool(),
		listCalendarEventsTool(),
		listNotificationsTool(),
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

type listFormsInput struct {
	Search string `json:"search"`
	Active *bool  `json:"active"`
	Limit  int    `json:"limit"`
}

func listFormsTool() Tool {
	return Tool{
		Name:        "forms.list",
		Description: "List forms in the workspace, optionally filtered by search text or active state.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"search":{"type":"string"},"active":{"type":"boolean"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listFormsInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			forms, err := env.Queries.PaginateForms(ctx, repository.PaginateFormsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Limit:       clampLimit(in.Limit),
				Offset:      0,
				Search:      optionalString(in.Search),
				Active:      in.Active,
			})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d forms.", len(forms)), Data: forms}, nil
		},
	}
}

type listFormResponsesInput struct {
	FormID string `json:"form_id"`
	Search string `json:"search"`
	Limit  int    `json:"limit"`
}

func listFormResponsesTool() Tool {
	return Tool{
		Name:        "forms.responses.list",
		Description: "List responses submitted to a form, newest first.",
		InputSchema: json.RawMessage(`{"type":"object","required":["form_id"],"properties":{"form_id":{"type":"string"},"search":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.FormResponsesObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listFormResponsesInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			formID, err := uuid.Parse(in.FormID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			responses, err := env.Queries.ListFormResponsesPage(ctx, repository.ListFormResponsesPageParams{
				FormID:       formID,
				WorkspaceID:  env.Actor.WorkspaceID,
				Search:       optionalString(in.Search),
				SearchFields: []string{},
				Limit:        clampLimit(in.Limit),
			})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d responses.", len(responses)), Data: responses}, nil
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

type listCalendarInput struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func listCalendarEventsTool() Tool {
	return Tool{
		Name:        "calendar.list",
		Description: "List calendar events visible to you between two RFC3339 timestamps (default: the next seven days).",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"from":{"type":"string","description":"RFC3339 start"},"to":{"type":"string","description":"RFC3339 end"}}}`),
		ObjectType:  repository.CalendarEventObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listCalendarInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}

			from := time.Now()
			to := from.Add(7 * 24 * time.Hour)
			var err error
			if strings.TrimSpace(in.From) != "" {
				from, err = time.Parse(time.RFC3339, in.From)
				if err != nil {
					return ToolResult{}, ErrInvalidInput
				}
			}
			if strings.TrimSpace(in.To) != "" {
				to, err = time.Parse(time.RFC3339, in.To)
				if err != nil {
					return ToolResult{}, ErrInvalidInput
				}
			}
			if !to.After(from) || to.Sub(from) > 90*24*time.Hour {
				return ToolResult{}, ErrInvalidInput
			}

			events, err := env.Queries.GetCalendarEventsInRangeByWorkspace(ctx, repository.GetCalendarEventsInRangeByWorkspaceParams{
				WorkspaceID: env.Actor.WorkspaceID,
				UserID:      env.Actor.UserID,
				IsPrivate:   true,
				StartTime:   pgtype.Timestamptz{Time: from, Valid: true},
				EndTime:     pgtype.Timestamptz{Time: to, Valid: true},
			})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d events.", len(events)), Data: events}, nil
		},
	}
}

type listNotificationsInput struct {
	Category string `json:"category"`
	Limit    int    `json:"limit"`
}

func listNotificationsTool() Tool {
	return Tool{
		Name:        "notifications.list",
		Description: "List your notifications in this workspace, newest first, optionally by category.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"category":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listNotificationsInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			items, err := env.Queries.ListNotifications(ctx, repository.ListNotificationsParams{
				UserID:      env.Actor.UserID,
				WorkspaceID: env.Actor.WorkspaceID,
				Limit:       clampLimit(in.Limit),
				Category:    optionalString(in.Category),
			})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d notifications.", len(items)), Data: items}, nil
		},
	}
}

type listWorkflowRunsInput struct {
	WorkflowID string `json:"workflow_id"`
	Status     string `json:"status"`
	Limit      int    `json:"limit"`
}

func listWorkflowRunsTool() Tool {
	return Tool{
		Name:        "workflows.runs.list",
		Description: "List recent workflow runs, optionally filtered by workflow or status.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"workflow_id":{"type":"string","description":"Workflow UUID"},"status":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":50}}}`),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in listWorkflowRunsInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}

			params := repository.ListWorkflowRunsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				PageOffset:  0,
				PageLimit:   clampLimit(in.Limit),
			}
			if in.WorkflowID != "" {
				workflowID, err := uuid.Parse(in.WorkflowID)
				if err != nil {
					return ToolResult{}, ErrInvalidInput
				}
				params.WorkflowID = pgtype.UUID{Bytes: workflowID, Valid: true}
			}
			if in.Status != "" {
				params.Status = &in.Status
			}

			runs, err := env.Queries.ListWorkflowRuns(ctx, params)
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: fmt.Sprintf("Found %d workflow runs.", len(runs)), Data: runs}, nil
		},
	}
}

type getFormInput struct {
	FormID string `json:"form_id"`
}

func getFormTool() Tool {
	return Tool{
		Name:        "forms.get",
		Description: "Get one form by id.",
		InputSchema: json.RawMessage(`{"type":"object","required":["form_id"],"properties":{"form_id":{"type":"string"}}}`),
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Handler: func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
			var in getFormInput
			if err := decodeInput(input, &in); err != nil {
				return ToolResult{}, err
			}
			formID, err := uuid.Parse(in.FormID)
			if err != nil {
				return ToolResult{}, ErrInvalidInput
			}
			form, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: env.Actor.WorkspaceID})
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Content: "Form " + form.Title, Data: form}, nil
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
