package workflow

import "bizMate/internal/data/repository"

// Template is a ready-made workflow recipe offered in the builder.
type Template struct {
	ID            string                           `json:"id"`
	Name          string                           `json:"name"`
	Description   string                           `json:"description"`
	Category      string                           `json:"category"`
	TriggerType   string                           `json:"trigger_type"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
}

var Templates = []Template{
	{
		ID:          "application-to-interview",
		Category:    "Hiring",
		Name:        "Application to interview",
		Description: "When a job application form is submitted, create a review task, book an interview slot and notify the hiring owner.",
		TriggerType: TriggerFormResponse,
		Actions: repository.WorkflowActionList{
			{Type: ActionCreateTask, Config: map[string]interface{}{
				"title":        "Review application from {{response.name}}",
				"description":  "New application received. Score: {{response.score}}",
				"priority":     2,
				"due_in_days":  2,
				"assignee_ids": []string{},
			}},
			{Type: ActionCreateEvent, Config: map[string]interface{}{
				"name":             "Interview: {{response.name}}",
				"description":      "First interview for the application.",
				"start_time":       "{{response.interview_time}}",
				"duration_minutes": 45,
			}},
			{Type: ActionNotify, Config: map[string]interface{}{
				"title": "New application: {{response.name}}",
				"body":  "A review task and an interview slot were created.",
				"link":  "/app/{{workspace_id}}/tasks",
			}},
		},
	},
	{
		ID:          "welcome-new-member",
		Category:    "Onboarding",
		Name:        "Welcome a new member",
		Description: "When someone joins the workspace, notify them and give them the Member role.",
		TriggerType: TriggerUserJoined,
		Actions: repository.WorkflowActionList{
			{Type: ActionNotify, Config: map[string]interface{}{
				"title":    "Welcome to the workspace",
				"body":     "Hi {{name}}, your workspace access is ready.",
				"user_ids": []string{"{{user_id}}"},
			}},
			{Type: ActionAssignRole, Config: map[string]interface{}{
				"user_id":   "{{user_id}}",
				"role_name": "Member",
			}},
		},
	},
	{
		ID:          "response-follow-up",
		Category:    "Forms",
		Name:        "Follow up on a response",
		Description: "When a form receives a response, create a follow-up task and notify the form owner.",
		TriggerType: TriggerFormResponse,
		Actions: repository.WorkflowActionList{
			{Type: ActionCreateTask, Config: map[string]interface{}{
				"title":       "Follow up: response to {{form_title}}",
				"description": "A new response arrived. Reach out within one day.",
				"priority":    1,
				"due_in_days": 1,
			}},
			{Type: ActionNotify, Config: map[string]interface{}{
				"title": "New response on {{form_title}}",
				"body":  "A follow-up task was created.",
				"link":  "/app/{{workspace_id}}/forms/{{form_id}}/responses",
			}},
		},
	},
	{
		ID:            "event-created-announce",
		Category:      "Calendar",
		Name:          "Announce a new event",
		Description:   "When a calendar event is created, notify its attendees with the details.",
		TriggerType:   TriggerCalendarEvent,
		TriggerConfig: repository.WorkflowTriggerConfig{"event": "created"},
		Actions: repository.WorkflowActionList{
			{Type: ActionNotify, Config: map[string]interface{}{
				"title":    "New event: {{name}}",
				"body":     "It starts at {{start_time}}.",
				"user_ids": []string{},
				"link":     "/app/{{workspace_id}}/calendar",
			}},
		},
	},
	{
		ID:          "invite-accepted-onboarding",
		Category:    "Onboarding",
		Name:        "Onboard an accepted invite",
		Description: "When an invite is accepted, create an onboarding task and notify the inviter.",
		TriggerType: TriggerInviteAccepted,
		Actions: repository.WorkflowActionList{
			{Type: ActionCreateTask, Config: map[string]interface{}{
				"title":       "Onboard {{email}}",
				"description": "New teammate joined. Set up their profile and first project.",
				"priority":    2,
				"due_in_days": 1,
			}},
			{Type: ActionNotify, Config: map[string]interface{}{
				"title": "Invite accepted by {{email}}",
				"body":  "An onboarding task was created.",
				"link":  "/app/{{workspace_id}}/hr",
			}},
		},
	},
}

func GetTemplate(id string) (Template, bool) {
	for _, template := range Templates {
		if template.ID == id {
			return template, true
		}
	}
	return Template{}, false
}
