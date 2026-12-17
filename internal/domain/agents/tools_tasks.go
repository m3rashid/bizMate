package agents

import (
	"encoding/json"
	"fmt"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/tasks"

	"github.com/google/uuid"
)

// Task tools beyond the original set. Each one binds a service operation, so the HTTP
// handlers and the agent share the same implementation.

func deleteTaskTool() Tool {
	return NewTool("tasks.delete", tasks.Delete, ToolOptions[tasks.DeleteInput, uuid.UUID]{
		Description: "Delete a task and its attachments. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelDelete,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(id uuid.UUID) string { return "Deleted task " + id.String() },
	})
}

func deleteTaskCommentTool() Tool {
	return NewTool("tasks.comments.delete", tasks.DeleteComment, ToolOptions[tasks.CommentDeleteInput, uuid.UUID]{
		Description: "Delete a comment from a task.",
		Schema:      json.RawMessage(`{"type":"object","required":["task_id","comment_id"],"properties":{"task_id":{"type":"string"},"comment_id":{"type":"string"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(id uuid.UUID) string { return "Deleted comment " + id.String() },
	})
}

func addChecklistItemTool() Tool {
	return NewTool("tasks.checklist.add", tasks.AddChecklistItem, ToolOptions[tasks.ChecklistAddInput, repository.TaskChecklistItem]{
		Description: "Add a checklist item to a task.",
		Schema:      json.RawMessage(`{"type":"object","required":["task_id","text"],"properties":{"task_id":{"type":"string"},"text":{"type":"string"},"position":{"type":"integer"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(item repository.TaskChecklistItem) string { return "Added checklist item " + item.Text },
	})
}

func updateChecklistItemTool() Tool {
	return NewTool("tasks.checklist.update", tasks.UpdateChecklistItem, ToolOptions[tasks.ChecklistUpdateInput, uuid.UUID]{
		Description: "Update a checklist item's text, done state or position.",
		Schema:      json.RawMessage(`{"type":"object","required":["task_id","item_id","text"],"properties":{"task_id":{"type":"string"},"item_id":{"type":"string"},"text":{"type":"string"},"done":{"type":"boolean"},"position":{"type":"integer"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(id uuid.UUID) string { return "Updated checklist item " + id.String() },
	})
}

func deleteChecklistItemTool() Tool {
	return NewTool("tasks.checklist.delete", tasks.DeleteChecklistItem, ToolOptions[tasks.ChecklistDeleteInput, uuid.UUID]{
		Description: "Delete a checklist item from a task.",
		Schema:      json.RawMessage(`{"type":"object","required":["task_id","item_id"],"properties":{"task_id":{"type":"string"},"item_id":{"type":"string"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(id uuid.UUID) string { return "Deleted checklist item " + id.String() },
	})
}

func listTaskLabelsTool() Tool {
	return NewTool("tasks.labels.list", tasks.ListLabels, ToolOptions[struct{}, []repository.TaskLabel]{
		Description: "List the task labels of the workspace.",
		Schema:      json.RawMessage(`{"type":"object","properties":{}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Summary:     func(labels []repository.TaskLabel) string { return fmt.Sprintf("Found %d labels.", len(labels)) },
	})
}

func createTaskLabelTool() Tool {
	return NewTool("tasks.labels.create", tasks.CreateLabel, ToolOptions[tasks.LabelCreateInput, repository.TaskLabel]{
		Description: "Create a task label.",
		Schema:      json.RawMessage(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"},"color":{"type":"string"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(label repository.TaskLabel) string { return "Created label " + label.Name },
	})
}

func deleteTaskLabelTool() Tool {
	return NewTool("tasks.labels.delete", tasks.DeleteLabel, ToolOptions[tasks.LabelDeleteInput, uuid.UUID]{
		Description: "Delete a task label.",
		Schema:      json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`),
		ObjectType:  repository.TaskObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Undo:        UndoNone,
		Summary:     func(id uuid.UUID) string { return "Deleted label " + id.String() },
	})
}

// TaskExtraReadTools and TaskExtraWriteTools close the gap between the task routes and the agent.
func TaskExtraReadTools() []Tool {
	return []Tool{listTaskLabelsTool()}
}

func TaskExtraWriteTools() []Tool {
	return []Tool{
		deleteTaskTool(),
		deleteTaskCommentTool(),
		addChecklistItemTool(),
		updateChecklistItemTool(),
		deleteChecklistItemTool(),
		createTaskLabelTool(),
		deleteTaskLabelTool(),
	}
}
