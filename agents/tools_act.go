package agents

import (
	"encoding/json"
	"fmt"

	"bizMate/repository"
	"bizMate/services/tasks"

	"github.com/google/uuid"
)

// CreateTools are the v1 write capabilities. Every one goes through the
// approval policy in the executor; none of them changes permissions.
func CreateTools() []Tool {
	return []Tool{
		NewTool("tasks.create", tasks.Create, ToolOptions[tasks.CreateInput, repository.Task]{
			Description: "Create a task in the workspace. The change is proposed and needs approval unless the agent may act within scope.",
			Schema:      json.RawMessage(`{"type":"object","required":["title"],"properties":{"title":{"type":"string"},"description":{"type":"string"},"status":{"type":"string","enum":["todo","in_progress","done","canceled"]},"priority":{"type":"integer","minimum":0,"maximum":4},"due_date":{"type":"string","description":"RFC3339 timestamp"},"project_id":{"type":"string"},"parent_id":{"type":"string"},"assignees":{"type":"array","items":{"type":"string"}},"label_ids":{"type":"array","items":{"type":"string"}}}}`),
			ObjectType:  repository.TaskObjectType,
			Level:       repository.PermissionLevelCreate,
			Risk:        RiskLowWrite,
			MCPTier:     MCPTierAct,
			Undo:        UndoDelete,
			Summary: func(task repository.Task) string {
				return fmt.Sprintf("Created task %q.", task.Title)
			},
			Prepare: func(input *tasks.CreateInput, env ToolEnv) {
				// the approval stored this id: the created task must carry it
				// so undo can find the object
				input.ID = env.ObjectID
				if input.SourceType == "" {
					input.SourceType = "agent"
				}
				if env.RunID != uuid.Nil {
					sourceID := env.RunID.String()
					input.SourceID = &sourceID
				}
			},
		}),
	}
}
