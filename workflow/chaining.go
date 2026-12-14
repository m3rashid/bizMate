package workflow

import (
	"context"

	"bizMate/repository"
)

// emitChainedTrigger re-enters the trigger pipeline after a workflow-caused
// write, so automation-created objects can start other workflows. depth bounds
// the chain; the per-workflow rate limit bounds the rest.
func emitChainedTrigger(ctx context.Context, wf repository.Workflow, run repository.WorkflowRun, action repository.WorkflowAction, output map[string]interface{}) {
	switch action.Type {
	case ActionCreateTask:
		taskID := toString(output["task_id"])
		if taskID == "" {
			return
		}
		dispatch(ctx, wf.WorkspaceID, TriggerTask, Source{Type: TriggerTask, ID: taskID}, repository.WorkflowTriggerConfig{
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
		dispatch(ctx, wf.WorkspaceID, TriggerCalendarEvent, Source{Type: TriggerCalendarEvent, ID: eventID}, repository.WorkflowTriggerConfig{
			"event":        "created",
			"event_id":     eventID,
			"name":         toString(output["name"]),
			"start_time":   toString(output["start_time"]),
			"workspace_id": wf.WorkspaceID.String(),
		}, "calendar_event_created:"+eventID, run.Depth+1)
	}
}
