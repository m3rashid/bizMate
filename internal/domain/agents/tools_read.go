package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	formdomain "bizMate/internal/domain/forms"
	"bizMate/internal/services/tasks"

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

// ReadTools are the v1 read-only capabilities, exposed to the runtime and MCP clients at the read tier.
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
		listActivityTool(),
		searchWorkspaceTool(),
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
	Status    string `json:"status" desc:"Task status filter" optional:"true"`
	ProjectID string `json:"project_id" desc:"Project UUID" optional:"true"`
	Search    string `json:"search" optional:"true"`
	Limit     int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listTasksTool() Tool {
	return NewReadTool("tasks.list", "List tasks in the workspace, optionally filtered by status, project or search text.",
		repository.TaskObjectType,
		func(rows []repository.Task) string { return fmt.Sprintf("Found %d tasks.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listTasksInput) ([]repository.Task, error) {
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
					return nil, ErrInvalidInput
				}
				params.ProjectID = pgtype.UUID{Bytes: projectID, Valid: true}
			}
			return env.Queries.ListTasks(ctx, params)
		})
}

type getProjectInput struct {
	ID string `json:"id"`
}

func getProjectTool() Tool {
	return NewReadTool("projects.get", "Read one project by id.",
		repository.ProjectObjectType,
		func(project repository.Project) string { return "Project: " + project.Name },
		func(ctx context.Context, env ToolEnv, in getProjectInput) (repository.Project, error) {
			id, err := uuid.Parse(in.ID)
			if err != nil {
				return repository.Project{}, ErrInvalidInput
			}
			return env.Queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
		})
}

type listProjectsInput struct {
	Status string `json:"status" optional:"true"`
	Search string `json:"search" optional:"true"`
	Limit  int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listProjectsTool() Tool {
	return NewReadTool("projects.list", "List projects in the workspace, optionally filtered by status or search text.",
		repository.ProjectObjectType,
		func(rows []repository.Project) string { return fmt.Sprintf("Found %d projects.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listProjectsInput) ([]repository.Project, error) {
			return env.Queries.ListProjects(ctx, repository.ListProjectsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Status:      optionalString(in.Status),
				Search:      optionalString(in.Search),
				PageOffset:  0,
				PageLimit:   clampLimit(in.Limit),
			})
		})
}

type getWorkflowInput struct {
	ID string `json:"id"`
}

func getWorkflowTool() Tool {
	return NewReadTool("workflows.get", "Read one workflow (automation) by id, including its trigger and actions.",
		repository.WorkflowObjectType,
		func(workflow repository.Workflow) string { return "Workflow: " + workflow.Name },
		func(ctx context.Context, env ToolEnv, in getWorkflowInput) (repository.Workflow, error) {
			id, err := uuid.Parse(in.ID)
			if err != nil {
				return repository.Workflow{}, ErrInvalidInput
			}
			return env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
		})
}

type listWorkflowsInput struct {
	Enabled *bool  `json:"enabled"`
	Search  string `json:"search" optional:"true"`
	Limit   int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listWorkflowsTool() Tool {
	return NewReadTool("workflows.list", "List automations (workflows) in the workspace with their trigger and enabled state.",
		repository.WorkflowObjectType,
		func(rows []repository.Workflow) string { return fmt.Sprintf("Found %d workflows.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listWorkflowsInput) ([]repository.Workflow, error) {
			return env.Queries.ListWorkflows(ctx, repository.ListWorkflowsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Enabled:     in.Enabled,
				Search:      optionalString(in.Search),
				PageOffset:  0,
				PageLimit:   clampLimit(in.Limit),
			})
		})
}

type listWorkflowRunsInput struct {
	WorkflowID string `json:"workflow_id" desc:"Workflow UUID" optional:"true"`
	Status     string `json:"status" optional:"true"`
	Limit      int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listWorkflowRunsTool() Tool {
	return NewReadTool("workflows.runs.list", "List recent workflow runs, optionally filtered by workflow or status.",
		repository.WorkflowObjectType,
		func(rows []repository.ListWorkflowRunsRow) string {
			return fmt.Sprintf("Found %d workflow runs.", len(rows))
		},
		func(ctx context.Context, env ToolEnv, in listWorkflowRunsInput) ([]repository.ListWorkflowRunsRow, error) {
			params := repository.ListWorkflowRunsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				PageOffset:  0,
				PageLimit:   clampLimit(in.Limit),
			}
			if in.WorkflowID != "" {
				workflowID, err := uuid.Parse(in.WorkflowID)
				if err != nil {
					return nil, ErrInvalidInput
				}
				params.WorkflowID = pgtype.UUID{Bytes: workflowID, Valid: true}
			}
			if in.Status != "" {
				params.Status = &in.Status
			}
			return env.Queries.ListWorkflowRuns(ctx, params)
		})
}

type listFormsInput struct {
	Search string `json:"search" optional:"true"`
	Active *bool  `json:"active"`
	Limit  int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listFormsTool() Tool {
	return NewReadTool("forms.list", "List forms in the workspace, optionally filtered by search text or active state.",
		repository.FormObjectType,
		func(rows []repository.PaginateFormsRow) string { return fmt.Sprintf("Found %d forms.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listFormsInput) ([]repository.PaginateFormsRow, error) {
			return env.Queries.PaginateForms(ctx, repository.PaginateFormsParams{
				WorkspaceID: env.Actor.WorkspaceID,
				Limit:       clampLimit(in.Limit),
				Offset:      0,
				Search:      optionalString(in.Search),
				Active:      in.Active,
			})
		})
}

type getFormInput struct {
	FormID string `json:"form_id"`
}

func getFormTool() Tool {
	return NewReadTool("forms.get", "Get one form by id.",
		repository.FormObjectType,
		func(form repository.Form) string { return "Form " + form.Title },
		func(ctx context.Context, env ToolEnv, in getFormInput) (repository.Form, error) {
			formID, err := uuid.Parse(in.FormID)
			if err != nil {
				return repository.Form{}, ErrInvalidInput
			}
			return env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: env.Actor.WorkspaceID})
		})
}

type listFormResponsesInput struct {
	FormID     string `json:"form_id"`
	Search     string `json:"search" optional:"true"`
	Status     string `json:"status" enum:"new|reviewed|archived" optional:"true"`
	AssigneeID string `json:"assignee_id" desc:"a user id, or unassigned" optional:"true"`
	From       string `json:"from" desc:"RFC3339 or YYYY-MM-DD" optional:"true"`
	To         string `json:"to" desc:"RFC3339 or YYYY-MM-DD" optional:"true"`
	Limit      int    `json:"limit" min:"1" max:"50" optional:"true"`
}

// parseFilterTime accepts RFC3339 or YYYY-MM-DD; a date-only upper bound covers the whole day.
func parseFilterTime(raw string, isUpperBound bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, ErrInvalidInput
	}
	if isUpperBound {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return &parsed, nil
}

func listFormResponsesTool() Tool {
	return NewReadTool("forms.responses.list", "List responses submitted to a form, newest first, optionally filtered by text, status, assignee or date range.",
		repository.FormResponsesObjectType,
		func(rows []repository.FormResponseView) string { return fmt.Sprintf("Found %d responses.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listFormResponsesInput) ([]repository.FormResponseView, error) {
			formID, err := parseUuidArg(in.FormID)
			if err != nil {
				return nil, err
			}
			form, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: formID, WorkspaceID: env.Actor.WorkspaceID})
			if err != nil {
				return nil, err
			}
			filter := repository.FormResponsesFilter{FormID: formID, WorkspaceID: env.Actor.WorkspaceID}
			if search := strings.TrimSpace(in.Search); search != "" {
				filter.Search = search
				filter.SearchFields = formdomain.FieldNames(form.FormBody)
			}
			if in.Status != "" {
				if in.Status != "new" && in.Status != "reviewed" && in.Status != "archived" {
					return nil, ErrInvalidInput
				}
				status := in.Status
				filter.Status = &status
			}
			if in.AssigneeID != "" {
				assignee := in.AssigneeID
				if assignee != "unassigned" {
					if _, err := parseUuidArg(assignee); err != nil {
						return nil, err
					}
				}
				filter.AssigneeID = &assignee
			}
			if filter.From, err = parseFilterTime(in.From, false); err != nil {
				return nil, err
			}
			if filter.To, err = parseFilterTime(in.To, true); err != nil {
				return nil, err
			}
			return repository.PaginateFormResponses(ctx, env.Queries, repository.PaginateFormResponsesParams{
				Limit:  int64(clampLimit(in.Limit)),
				Offset: 0,
				Filter: filter,
			})
		})
}

func listWorkspaceMembersTool() Tool {
	return NewReadTool("workspace.members", "List the people in the workspace.",
		repository.WorkspaceObjectType,
		func(rows []repository.ListWorkspaceMembersRow) string {
			return fmt.Sprintf("Found %d members.", len(rows))
		},
		func(ctx context.Context, env ToolEnv, _ struct{}) ([]repository.ListWorkspaceMembersRow, error) {
			return env.Queries.ListWorkspaceMembers(ctx, env.Actor.WorkspaceID)
		})
}

type listCalendarInput struct {
	From string `json:"from" desc:"RFC3339 start" optional:"true"`
	To   string `json:"to" desc:"RFC3339 end" optional:"true"`
}

func listCalendarEventsTool() Tool {
	return NewReadTool("calendar.list", "List calendar events visible to you between two RFC3339 timestamps (default: the next seven days).",
		repository.CalendarEventObjectType,
		func(rows []repository.CalendarEvent) string { return fmt.Sprintf("Found %d events.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listCalendarInput) ([]repository.CalendarEvent, error) {
			from := time.Now()
			to := from.Add(7 * 24 * time.Hour)
			var err error
			if strings.TrimSpace(in.From) != "" {
				from, err = time.Parse(time.RFC3339, in.From)
				if err != nil {
					return nil, ErrInvalidInput
				}
			}
			if strings.TrimSpace(in.To) != "" {
				to, err = time.Parse(time.RFC3339, in.To)
				if err != nil {
					return nil, ErrInvalidInput
				}
			}
			if !to.After(from) || to.Sub(from) > 90*24*time.Hour {
				return nil, ErrInvalidInput
			}
			return env.Queries.GetCalendarEventsInRangeByWorkspace(ctx, repository.GetCalendarEventsInRangeByWorkspaceParams{
				WorkspaceID: env.Actor.WorkspaceID,
				UserID:      env.Actor.UserID,
				IsPrivate:   true,
				StartTime:   pgtype.Timestamptz{Time: from, Valid: true},
				EndTime:     pgtype.Timestamptz{Time: to, Valid: true},
			})
		})
}

type searchInput struct {
	Query string `json:"query"`
	Limit int    `json:"limit" min:"1" max:"20" optional:"true"`
}

type searchResults struct {
	Tasks     []repository.Task             `json:"tasks"`
	Projects  []repository.Project          `json:"projects"`
	Workflows []repository.Workflow         `json:"workflows"`
	Forms     []repository.PaginateFormsRow `json:"forms"`
}

func searchWorkspaceTool() Tool {
	return NewReadTool("workspace.search", "Search tasks, projects, workflows and forms by text.",
		repository.WorkspaceObjectType,
		func(out searchResults) string {
			return fmt.Sprintf("Found %d tasks, %d projects, %d workflows, %d forms.", len(out.Tasks), len(out.Projects), len(out.Workflows), len(out.Forms))
		},
		func(ctx context.Context, env ToolEnv, in searchInput) (searchResults, error) {
			query := strings.TrimSpace(in.Query)
			if query == "" {
				return searchResults{}, ErrInvalidInput
			}
			limit := clampLimit(in.Limit)
			search := &query
			out := searchResults{}
			var err error
			if out.Tasks, err = env.Queries.ListTasks(ctx, repository.ListTasksParams{
				WorkspaceID: env.Actor.WorkspaceID, Search: search, PageLimit: limit,
			}); err != nil {
				return out, err
			}
			if out.Projects, err = env.Queries.ListProjects(ctx, repository.ListProjectsParams{
				WorkspaceID: env.Actor.WorkspaceID, Search: search, PageLimit: limit,
			}); err != nil {
				return out, err
			}
			if out.Workflows, err = env.Queries.ListWorkflows(ctx, repository.ListWorkflowsParams{
				WorkspaceID: env.Actor.WorkspaceID, Search: search, PageLimit: limit,
			}); err != nil {
				return out, err
			}
			out.Forms, err = env.Queries.PaginateForms(ctx, repository.PaginateFormsParams{
				WorkspaceID: env.Actor.WorkspaceID, Search: search, Limit: limit,
			})
			return out, err
		})
}

type listActivityInput struct {
	ObjectType string `json:"object_type" optional:"true"`
	AgentID    string `json:"agent_id" optional:"true"`
	Limit      int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listActivityTool() Tool {
	return NewReadTool("activity.list", "List recent activity in the workspace, optionally filtered by object type or agent.",
		repository.ActivityObjectType,
		func(rows []mongostore.Log) string { return fmt.Sprintf("Found %d activity entries.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listActivityInput) ([]mongostore.Log, error) {
			mongoConn, err := dbx.GetMongoDB()
			if err != nil {
				return nil, err
			}
			return mongostore.PaginateWorkspaceActivity(ctx, mongoConn, mongostore.PaginateWorkspaceActivityParams{
				Limit:       int64(clampLimit(in.Limit)),
				Offset:      0,
				WorkspaceID: env.Actor.WorkspaceID,
				Filters: mongostore.ActivityFilters{
					ObjectType: in.ObjectType,
					AgentID:    in.AgentID,
				},
			})
		})
}

type listNotificationsInput struct {
	Category string `json:"category" optional:"true"`
	Limit    int    `json:"limit" min:"1" max:"50" optional:"true"`
}

func listNotificationsTool() Tool {
	return NewReadTool("notifications.list", "List your notifications in this workspace, newest first, optionally by category.",
		repository.WorkspaceObjectType,
		func(rows []repository.Notification) string { return fmt.Sprintf("Found %d notifications.", len(rows)) },
		func(ctx context.Context, env ToolEnv, in listNotificationsInput) ([]repository.Notification, error) {
			return env.Queries.ListNotifications(ctx, repository.ListNotificationsParams{
				UserID:      env.Actor.UserID,
				WorkspaceID: env.Actor.WorkspaceID,
				Limit:       clampLimit(in.Limit),
				Category:    optionalString(in.Category),
			})
		})
}
