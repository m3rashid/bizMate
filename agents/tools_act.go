package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxTaskTitleRunes = 200

var taskStatuses = map[string]bool{"todo": true, "in_progress": true, "done": true, "canceled": true}

// CreateTools are the v1 write capabilities. Every one goes through the
// approval policy in the executor; none of them changes permissions.
func CreateTools() []Tool {
	return []Tool{createTaskTool()}
}

type createTaskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    int16  `json:"priority"`
	DueDate     string `json:"due_date"`
}

func createTaskTool() Tool {
	return Tool{
		Name:        "tasks.create",
		Description: "Create a task in the workspace. The change is proposed and needs approval unless the agent may act within scope.",
		InputSchema: json.RawMessage(`{"type":"object","required":["title"],"properties":{"title":{"type":"string"},"description":{"type":"string"},"status":{"type":"string","enum":["todo","in_progress","done","canceled"]},"priority":{"type":"integer","minimum":0,"maximum":4},"due_date":{"type":"string","description":"RFC3339 timestamp"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelCreate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoDelete,
		Handler:     createTaskHandler,
	}
}

func createTaskHandler(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error) {
	var in createTaskInput
	if err := decodeInput(input, &in); err != nil {
		return ToolResult{}, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" || len([]rune(title)) > maxTaskTitleRunes {
		return ToolResult{}, ErrInvalidInput
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "todo"
	}
	if !taskStatuses[status] {
		return ToolResult{}, ErrInvalidInput
	}
	if in.Priority < 0 || in.Priority > 4 {
		return ToolResult{}, ErrInvalidInput
	}
	dueDate := pgtype.Timestamptz{}
	if strings.TrimSpace(in.DueDate) != "" {
		parsed, err := time.Parse(time.RFC3339, in.DueDate)
		if err != nil {
			return ToolResult{}, ErrInvalidInput
		}
		dueDate = pgtype.Timestamptz{Time: parsed, Valid: true}
	}
	if env.ObjectID == uuid.Nil {
		return ToolResult{}, ErrInvalidInput
	}

	sourceID := env.RunID.String()
	task, err := env.Queries.CreateTask(ctx, repository.CreateTaskParams{
		ID:          env.ObjectID,
		WorkspaceID: env.Actor.WorkspaceID,
		Title:       title,
		Description: in.Description,
		Status:      status,
		Priority:    in.Priority,
		DueDate:     dueDate,
		SourceType:  "agent",
		SourceID:    &sourceID,
		CreatedByID: env.Actor.UserID,
	})
	if err != nil {
		// idempotent retry: the object id is fixed at proposal time
		existing, getErr := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: env.ObjectID, WorkspaceID: env.Actor.WorkspaceID})
		if getErr == nil {
			return ToolResult{Content: fmt.Sprintf("Task %q already exists.", existing.Title), Data: existing}, nil
		}
		return ToolResult{}, err
	}

	// shortcut: agent-created tasks do not dispatch workflow triggers yet,
	// which also prevents workflow -> agent -> workflow recursion. Dispatch
	// once the engine can detect cycles.
	return ToolResult{Content: fmt.Sprintf("Created task %q.", task.Title), Data: task}, nil
}
