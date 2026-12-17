package agents

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

func workspaceToolEnv(env *harness.Env) ToolEnv {
	return ToolEnv{Actor: permissionservice.Actor{UserID: env.User.ID, WorkspaceID: env.Workspace.ID}, Queries: env.Queries}
}

// TestProjectToolsCoverTheHumanSurface: create with members, update, delete.
func TestProjectToolsCoverTheHumanSurface(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	toolEnv := workspaceToolEnv(env)
	registry := DefaultRegistry()

	invoke := func(name, input string) ToolResult {
		t.Helper()
		result, err := registry.Invoke(ctx, toolEnv, name, json.RawMessage(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}

	projectID := invoke("projects.create", `{"name":"Launch","status":"active","members":["`+env.User.ID.String()+`"]}`).Data.(map[string]string)["id"]
	invoke("projects.update", `{"id":"`+projectID+`","name":"Launch v2","status":"paused"}`)
	project, err := env.Queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: uuid.MustParse(projectID), WorkspaceID: env.Workspace.ID})
	if err != nil || project.Name != "Launch v2" || project.Status != "paused" {
		t.Fatalf("project after update = %+v, err = %v", project, err)
	}
	invoke("projects.delete", `{"id":"`+projectID+`"}`)
	if _, err := env.Queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: uuid.MustParse(projectID), WorkspaceID: env.Workspace.ID}); err == nil {
		t.Fatal("project still readable after delete")
	}
}

// TestNotificationToolsCoverTheHumanSurface: unread count, mark read, preferences.
func TestNotificationToolsCoverTheHumanSurface(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	toolEnv := workspaceToolEnv(env)
	registry := DefaultRegistry()

	notificationID := uuid.Must(uuid.NewV7())
	if _, err := env.Queries.CreateNotification(ctx, repository.CreateNotificationParams{
		ID: notificationID, WorkspaceID: env.Workspace.ID, UserID: env.User.ID,
		Category: "task_assigned", Title: "Ping", Link: "/app", InApp: true,
	}); err != nil {
		t.Fatalf("seed notification: %v", err)
	}

	invoke := func(name, input string) ToolResult {
		t.Helper()
		result, err := registry.Invoke(ctx, toolEnv, name, json.RawMessage(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}

	if count := invoke("notifications.unread_count", `{}`).Data.(int64); count != 1 {
		t.Fatalf("unread = %d, want 1", count)
	}
	invoke("notifications.mark_read", `{"notification_id":"`+notificationID.String()+`"}`)
	if count := invoke("notifications.unread_count", `{}`).Data.(int64); count != 0 {
		t.Fatalf("unread after mark_read = %d, want 0", count)
	}

	invoke("notifications.update_preference", `{"category":"task_assigned","in_app":false,"email":true}`)
	for _, preference := range invoke("notifications.preferences", `{}`).Data.([]contracts.NotificationPreference) {
		if preference.Category == "task_assigned" && (preference.InApp || !preference.Email) {
			t.Fatalf("preference not applied: %+v", preference)
		}
	}
}

// TestTaskExtraToolsCoverTheHumanSurface: checklist, labels, comment delete, task delete.
func TestTaskExtraToolsCoverTheHumanSurface(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	toolEnv := workspaceToolEnv(env)
	registry := DefaultRegistry()

	invoke := func(name, input string) ToolResult {
		t.Helper()
		result, err := registry.Invoke(ctx, toolEnv, name, json.RawMessage(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}

	taskID := invoke("tasks.create", `{"title":"Checklist host"}`).Data.(repository.Task).ID
	itemID := invoke("tasks.checklist.add", `{"task_id":"`+taskID.String()+`","text":"first step"}`).Data.(repository.TaskChecklistItem).ID
	invoke("tasks.checklist.update", `{"task_id":"`+taskID.String()+`","item_id":"`+itemID.String()+`","text":"first step done","done":true}`)
	invoke("tasks.checklist.delete", `{"task_id":"`+taskID.String()+`","item_id":"`+itemID.String()+`"}`)

	labelID := invoke("tasks.labels.create", `{"name":"urgent","color":"#ff0000"}`).Data.(repository.TaskLabel).ID
	if labels := invoke("tasks.labels.list", `{}`).Data.([]repository.TaskLabel); len(labels) != 1 || labels[0].ID != labelID {
		t.Fatalf("labels = %+v, want only %s", labels, labelID)
	}
	invoke("tasks.labels.delete", `{"id":"`+labelID.String()+`"}`)

	comment := invoke("tasks.comment", `{"id":"`+taskID.String()+`","body":"a note"}`).Data.(repository.TaskComment)
	invoke("tasks.comments.delete", `{"task_id":"`+taskID.String()+`","comment_id":"`+comment.ID.String()+`"}`)

	invoke("tasks.delete", `{"id":"`+taskID.String()+`"}`)
	if _, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: taskID, WorkspaceID: env.Workspace.ID}); err == nil {
		t.Fatal("task still readable after delete")
	}
}

// TestWorkflowToolsCoverTheHumanSurface: create, dry-run, update, run, delete.
func TestWorkflowToolsCoverTheHumanSurface(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	toolEnv := workspaceToolEnv(env)
	registry := DefaultRegistry()

	invoke := func(name, input string) ToolResult {
		t.Helper()
		result, err := registry.Invoke(ctx, toolEnv, name, json.RawMessage(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}

	workflowID := invoke("workflows.create", `{"name":"Agent flow","trigger_type":"task","actions":[{"type":"stop","config":{}}]}`).Data.(map[string]string)["id"]
	invoke("workflows.test", `{"trigger_type":"task","actions":[{"type":"stop","config":{}}],"trigger_payload":{}}`)
	invoke("workflows.update", `{"id":"`+workflowID+`","name":"Agent flow v2","trigger_type":"task","actions":[{"type":"stop","config":{}}]}`)
	if wf, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: uuid.MustParse(workflowID), WorkspaceID: env.Workspace.ID}); err != nil || wf.Name != "Agent flow v2" {
		t.Fatalf("workflow after update = %+v, err = %v", wf, err)
	}
	invoke("workflows.run", `{"id":"`+workflowID+`"}`)
	invoke("workflows.delete", `{"id":"`+workflowID+`"}`)
	if _, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: uuid.MustParse(workflowID), WorkspaceID: env.Workspace.ID}); err == nil {
		t.Fatal("workflow still readable after delete")
	}
}

// TestCalendarExtraToolsCoverTheHumanSurface: create, get, update, delete a plain event.
func TestCalendarExtraToolsCoverTheHumanSurface(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	toolEnv := workspaceToolEnv(env)
	registry := DefaultRegistry()

	invoke := func(name, input string) ToolResult {
		t.Helper()
		result, err := registry.Invoke(ctx, toolEnv, name, json.RawMessage(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}

	start := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	end := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	eventID := invoke("events.create", `{"name":"Standup","start_time":"`+start+`","end_time":"`+end+`"}`).Data.(map[string]string)["id"]
	invoke("events.get", `{"id":"`+eventID+`"}`)
	invoke("events.update", `{"event_id":"`+eventID+`","name":"Standup v2","start_time":"`+start+`","end_time":"`+end+`"}`)
	invoke("events.delete", `{"id":"`+eventID+`"}`)
	if _, err := env.Queries.GetCalendarEventMeta(ctx, repository.GetCalendarEventMetaParams{ID: uuid.MustParse(eventID), WorkspaceID: env.Workspace.ID}); err == nil {
		t.Fatal("event still readable after delete")
	}
}
