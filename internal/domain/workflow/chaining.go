package workflow

import (
	"context"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
)

// emitChainedTrigger re-enters triggering after a workflow write so created objects can start workflows; depth caps it.
func emitChainedTrigger(ctx context.Context, wf repository.Workflow, run repository.WorkflowRun, action model.WorkflowAction, output map[string]interface{}) {
	switch action.Type {
	case ActionCreateTask:
		taskID := toString(output["task_id"])
		if taskID == "" {
			return
		}
		dispatch(ctx, wf.WorkspaceID, TriggerTask, Source{Type: TriggerTask, ID: taskID}, model.WorkflowTriggerConfig{
			"event":        "created",
			"task_id":      taskID,
			"title":        toString(output["title"]),
			"workspace_id": wf.WorkspaceID.String(),
		}, "task_created:"+taskID, run.Depth+1)
	case ActionCreateEvent:
		eventID := toString(output["event_id"])
		if eventID == "" {
			return
		}
		dispatch(ctx, wf.WorkspaceID, TriggerCalendarEvent, Source{Type: TriggerCalendarEvent, ID: eventID}, model.WorkflowTriggerConfig{
			"event":        "created",
			"event_id":     eventID,
			"name":         toString(output["name"]),
			"start_time":   toString(output["start_time"]),
			"workspace_id": wf.WorkspaceID.String(),
		}, "calendar_event_created:"+eventID, run.Depth+1)
	}
}
