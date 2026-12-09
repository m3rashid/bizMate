package notifications

import (
	"context"
	"fmt"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/jackc/pgx/v5/pgtype"
)

// NotifyFormResponse records a notification for the form owner and queues an
// email when the form and the owner's preferences allow it. Best-effort: a
// failure never affects the saved response.
func NotifyFormResponse(ctx context.Context, queries *repository.Queries, form repository.Form, responseID string) {
	owner, err := queries.GetUserById(ctx, form.CreatedByID)
	if err != nil {
		return
	}

	stored, err := queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
		UserID:      owner.ID,
		WorkspaceID: form.WorkspaceID,
	})
	if err != nil {
		return
	}

	inApp, email := resolveNotificationDelivery(stored, FormResponseCategory)
	// the form's own toggle still gates email
	if form.SendResponseEmail == nil || !*form.SendResponseEmail {
		email = false
	}
	if !inApp && !email {
		return
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return
	}

	subjectID := responseID
	if _, err := queries.CreateNotification(ctx, repository.CreateNotificationParams{
		ID:           id,
		WorkspaceID:  form.WorkspaceID,
		UserID:       owner.ID,
		Category:     FormResponseCategory,
		Title:        i18n.ToLocalStringInLang(owner.Locale, "New response to {{.Form}}", map[string]interface{}{"Form": form.Title}),
		Body:         i18n.ToLocalStringInLang(owner.Locale, "You received a new response on your form.", nil),
		Link:         fmt.Sprintf("/app/%s/forms/%s/responses", form.WorkspaceID, form.ID),
		EntityID:     pgtype.UUID{Bytes: form.ID, Valid: true},
		SubjectID:    &subjectID,
		InApp:        inApp,
		PendingEmail: email,
	}); err != nil {
		go utils.LogError(
			notify_form_response,
			owner.Email,
			form.WorkspaceID,
			repository.FormResponsesObjectType,
			repository.LogData{"error": "could not create response notification: " + err.Error(), "form_id": form.ID.String()},
		)
	}
}
