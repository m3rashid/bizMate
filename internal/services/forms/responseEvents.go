// Package forms is the form domain shared by HTTP handlers and workers.
package forms

import (
	"context"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/services/notifications"

	"github.com/google/uuid"
)

// AfterResponseCreated fans out a newly stored response: the owner and every member matched by the
// form's routing rules are notified, then the form_response trigger fires. Never blocks the save.
func AfterResponseCreated(ctx context.Context, queries *repository.Queries, form repository.Form, responseID uuid.UUID, responses map[string]interface{}, submittedBy uuid.UUID) {
	extraRecipients := []uuid.UUID{}
	for _, rule := range form.NotificationRules {
		if !workflow.EvaluateConditions(rule.Condition, responses) {
			continue
		}
		for _, rawUserID := range rule.UserIDs {
			if userID, err := uuid.Parse(rawUserID); err == nil {
				extraRecipients = append(extraRecipients, userID)
			}
		}
	}
	notifications.NotifyFormResponse(ctx, queries, form, responseID.String(), extraRecipients)

	go workflow.Dispatch(context.Background(), form.WorkspaceID, workflow.TriggerFormResponse, model.WorkflowTriggerConfig{
		"event":           "created",
		"form_id":         form.ID.String(),
		"form_title":      form.Title,
		"response_id":     responseID.String(),
		"response":        responses,
		"workspace_id":    form.WorkspaceID.String(),
		"submitted_by_id": submittedBy.String(),
	}, "form_response:"+responseID.String())
}
