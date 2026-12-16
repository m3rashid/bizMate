package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/services/invites"
	"bizMate/services/tasks"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// CreateTools are the v1 write capabilities. Every one goes through the
// approval policy in the executor; none of them changes permissions.
type createEventInput struct {
	Name      string `json:"name"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Location  string `json:"location"`
	IsAllDay  bool   `json:"is_all_day"`
}

func createEventTool() Tool {
	return NewQueriesTool("events.create", func(ctx context.Context, env ToolEnv, in createEventInput) (map[string]string, error) {
		name := strings.TrimSpace(in.Name)
		if name == "" || len(name) > 200 {
			return nil, ErrInvalidInput
		}
		start, err := time.Parse(time.RFC3339, in.StartTime)
		if err != nil {
			return nil, ErrInvalidInput
		}
		end, err := time.Parse(time.RFC3339, in.EndTime)
		if err != nil || !end.After(start) {
			return nil, ErrInvalidInput
		}
		if env.ObjectID == uuid.Nil {
			// act-within-scope and MCP act calls reach the handler without the
			// pre-generated id the approval path provides
			id, err := utils.GenerateUuidV7()
			if err != nil {
				return nil, err
			}
			env.ObjectID = id
		}
		if err := env.Queries.CreateCalendarEvent(ctx, repository.CreateCalendarEventParams{
			WorkspaceID: env.Actor.WorkspaceID,
			ID:          env.ObjectID,
			Name:        name,
			StartTime:   pgtype.Timestamptz{Time: start, Valid: true},
			EndTime:     pgtype.Timestamptz{Time: end, Valid: true},
			CreatedByID: env.Actor.UserID,
			Location:    optionalString(in.Location),
			IsAllDay:    in.IsAllDay,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": env.ObjectID.String()}, nil
	}, ToolOptions[createEventInput, map[string]string]{
		Description: "Create a calendar event. The change is proposed and needs approval unless the agent may act within scope.",
		Schema:      json.RawMessage(`{"type":"object","required":["name","start_time","end_time"],"properties":{"name":{"type":"string"},"start_time":{"type":"string","description":"RFC3339"},"end_time":{"type":"string","description":"RFC3339"},"location":{"type":"string"},"is_all_day":{"type":"boolean"}}}`),
		ObjectType:  repository.CalendarEventObjectType,
		Level:       repository.PermissionLevelCreate,
		Risk:        RiskLowWrite,
		MCPTier:     MCPTierAct,
		Summary:     func(out map[string]string) string { return "Created event " + out["id"] },
	})
}

type sendNotificationInput struct {
	UserID string `json:"user_id"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Link   string `json:"link"`
}

func sendNotificationTool() Tool {
	return NewQueriesTool("notifications.send", func(ctx context.Context, env ToolEnv, in sendNotificationInput) (map[string]string, error) {
		userID, err := uuid.Parse(in.UserID)
		if err != nil || strings.TrimSpace(in.Title) == "" {
			return nil, ErrInvalidInput
		}
		member, err := env.Queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
			UserID: userID, WorkspaceID: env.Actor.WorkspaceID,
		})
		if err != nil {
			return nil, err
		}
		if !member {
			return nil, ErrInvalidInput
		}

		id, err := utils.GenerateUuidV7()
		if err != nil {
			return nil, err
		}
		// the model supplies the link: only app-relative or http(s) may be stored
		link := utils.SafeNotificationLink(in.Link)
		if link == "" {
			link = "/app/" + env.Actor.WorkspaceID.String()
		}
		if _, err := env.Queries.CreateNotification(ctx, repository.CreateNotificationParams{
			ID:          id,
			WorkspaceID: env.Actor.WorkspaceID,
			UserID:      userID,
			Category:    "agent",
			Title:       in.Title,
			Body:        in.Body,
			Link:        link,
			InApp:       true,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[sendNotificationInput, map[string]string]{
		Description: "Send an in-app notification to a member of this workspace.",
		Schema:      json.RawMessage(`{"type":"object","required":["user_id","title"],"properties":{"user_id":{"type":"string"},"title":{"type":"string"},"body":{"type":"string"},"link":{"type":"string"}}}`),
		ObjectType:  repository.WorkspaceObjectType,
		Level:       repository.PermissionLevelCreate,
		// high risk: the content can be steered by attacker-controlled input
		// (form responses) and lands in another member's inbox, so it always
		// needs a person even under act_within_scope
		Risk:    RiskHighWrite,
		MCPTier: MCPTierAct,
		Summary: func(out map[string]string) string { return "Sent notification " + out["id"] },
	})
}

type publishWorkflowInput struct {
	WorkflowID string `json:"workflow_id"`
}

func publishWorkflowTool() Tool {
	return NewQueriesTool("workflows.publish", func(ctx context.Context, env ToolEnv, in publishWorkflowInput) (map[string]string, error) {
		id, err := uuid.Parse(in.WorkflowID)
		if err != nil {
			return nil, ErrInvalidInput
		}
		workflow, err := env.Queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
		if err != nil {
			return nil, err
		}
		if err := env.Queries.UpdateWorkflow(ctx, repository.UpdateWorkflowParams{
			ID:            workflow.ID,
			WorkspaceID:   workflow.WorkspaceID,
			Name:          workflow.Name,
			Description:   workflow.Description,
			Enabled:       true,
			TriggerType:   workflow.TriggerType,
			TriggerConfig: workflow.TriggerConfig,
			Conditions:    workflow.Conditions,
			Actions:       workflow.Actions,
			Graph:         workflow.Graph,
			UpdatedByID:   pgtype.UUID{Bytes: env.Actor.UserID, Valid: true},
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": workflow.ID.String()}, nil
	}, ToolOptions[publishWorkflowInput, map[string]string]{
		Description: "Publish (enable) a workflow after reviewing it. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["workflow_id"],"properties":{"workflow_id":{"type":"string"}}}`),
		ObjectType:  repository.WorkflowObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Summary:     func(out map[string]string) string { return "Published workflow " + out["id"] },
	})
}

type publishFormInput struct {
	FormID string `json:"form_id"`
}

func publishFormTool() Tool {
	return NewQueriesTool("forms.publish", func(ctx context.Context, env ToolEnv, in publishFormInput) (map[string]string, error) {
		id, err := uuid.Parse(in.FormID)
		if err != nil {
			return nil, ErrInvalidInput
		}
		form, err := env.Queries.GetFormById(ctx, repository.GetFormByIdParams{ID: id, WorkspaceID: env.Actor.WorkspaceID})
		if err != nil {
			return nil, err
		}
		activeValue := true
		if err := env.Queries.UpdateForm(ctx, repository.UpdateFormParams{
			ID:                      form.ID,
			WorkspaceID:             form.WorkspaceID,
			Title:                   form.Title,
			Description:             form.Description,
			Active:                  &activeValue,
			SendResponseEmail:       form.SendResponseEmail,
			AllowAnonymousResponses: form.AllowAnonymousResponses,
			AllowMultipleResponses:  form.AllowMultipleResponses,
			SubmitText:              form.SubmitText,
			CancelText:              form.CancelText,
			LogoUrl:                 form.LogoUrl,
			PrimaryColor:            form.PrimaryColor,
			ThankYouMessage:         form.ThankYouMessage,
			RedirectUrl:             form.RedirectUrl,
			MaxResponses:            form.MaxResponses,
			ClosesAt:                form.ClosesAt,
			OneResponsePerEmail:     form.OneResponsePerEmail,
			AllowResponseUpdate:     form.AllowResponseUpdate,
			NotificationRules:       form.NotificationRules,
		}); err != nil {
			return nil, err
		}
		return map[string]string{"id": form.ID.String()}, nil
	}, ToolOptions[publishFormInput, map[string]string]{
		Description: "Publish (activate) a form after reviewing it. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["form_id"],"properties":{"form_id":{"type":"string"}}}`),
		ObjectType:  repository.FormObjectType,
		Level:       repository.PermissionLevelUpdate,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Summary:     func(out map[string]string) string { return "Published form " + out["id"] },
	})
}

// taskIDFromInput is the target resolver shared by the task write tools.
func taskIDFromInput(input json.RawMessage) (uuid.UUID, error) {
	var in struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return uuid.Nil, ErrInvalidInput
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return uuid.Nil, ErrInvalidInput
	}
	return id, nil
}

type inviteMemberInput struct {
	Email string `json:"email"`
}

func inviteMemberTool() Tool {
	return NewQueriesTool("members.invite", func(ctx context.Context, env ToolEnv, in inviteMemberInput) (map[string]string, error) {
		id, err := invites.Create(ctx, env.Queries, env.Actor.WorkspaceID, env.Actor.UserID, in.Email)
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": id.String()}, nil
	}, ToolOptions[inviteMemberInput, map[string]string]{
		Description: "Invite a person to this workspace by email. Requires approval.",
		Schema:      json.RawMessage(`{"type":"object","required":["email"],"properties":{"email":{"type":"string","format":"email"}}}`),
		ObjectType:  repository.WorkspaceInviteObjectType,
		Level:       repository.PermissionLevelCreate,
		Risk:        RiskHighWrite,
		MCPTier:     MCPTierAct,
		Summary:     func(out map[string]string) string { return "Invited member " + out["id"] },
	})
}

func CreateTools() []Tool {
	return []Tool{
		createEventTool(),
		sendNotificationTool(),
		publishWorkflowTool(),
		publishFormTool(),
		inviteMemberTool(),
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
		NewTool("tasks.update", tasks.Update, ToolOptions[tasks.UpdateInput, repository.Task]{
			Description: "Update a task's title, description, priority, due date or project.",
			Schema:      json.RawMessage(`{"type":"object","required":["id"],"properties":{"id":{"type":"string"},"title":{"type":"string"},"description":{"type":"string"},"priority":{"type":"integer","minimum":0,"maximum":4},"due_date":{"type":"string","description":"RFC3339 timestamp"},"project_id":{"type":"string"}}}`),
			ObjectType:  repository.TaskObjectType,
			Level:       repository.PermissionLevelUpdate,
			Risk:        RiskLowWrite,
			MCPTier:     MCPTierAct,
			Undo:        UndoRestore,
			TargetID:    taskIDFromInput,
			Summary:     func(task repository.Task) string { return fmt.Sprintf("Updated task %q.", task.Title) },
		}),
		NewTool("tasks.status", tasks.UpdateStatus, ToolOptions[tasks.StatusInput, repository.Task]{
			Description: "Change a task's status.",
			Schema:      json.RawMessage(`{"type":"object","required":["id","status"],"properties":{"id":{"type":"string"},"status":{"type":"string","enum":["todo","in_progress","done","canceled"]}}}`),
			ObjectType:  repository.TaskObjectType,
			Level:       repository.PermissionLevelUpdate,
			Risk:        RiskLowWrite,
			MCPTier:     MCPTierAct,
			Undo:        UndoRestore,
			TargetID:    taskIDFromInput,
			Summary:     func(task repository.Task) string { return fmt.Sprintf("Task %q is now %s.", task.Title, task.Status) },
		}),
		NewTool("tasks.assign", tasks.Assign, ToolOptions[tasks.AssignInput, repository.Task]{
			Description: "Replace the assignees of a task.",
			Schema:      json.RawMessage(`{"type":"object","required":["id","assignees"],"properties":{"id":{"type":"string"},"assignees":{"type":"array","items":{"type":"string"}}}}`),
			ObjectType:  repository.TaskObjectType,
			Level:       repository.PermissionLevelUpdate,
			Risk:        RiskLowWrite,
			MCPTier:     MCPTierAct,
			Undo:        UndoRestore,
			TargetID:    taskIDFromInput,
			Summary:     func(task repository.Task) string { return fmt.Sprintf("Reassigned task %q.", task.Title) },
		}),
		NewTool("tasks.comment", tasks.Comment, ToolOptions[tasks.CommentInput, repository.TaskComment]{
			Description: "Add a comment to a task.",
			Schema:      json.RawMessage(`{"type":"object","required":["id","body"],"properties":{"id":{"type":"string"},"body":{"type":"string"}}}`),
			ObjectType:  repository.TaskObjectType,
			Level:       repository.PermissionLevelUpdate,
			Risk:        RiskLowWrite,
			MCPTier:     MCPTierAct,
			Undo:        UndoNone,
			Summary:     func(comment repository.TaskComment) string { return "Comment added." },
		}),
	}
}
