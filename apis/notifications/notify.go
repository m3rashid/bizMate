package notifications

import (
	"context"
	"fmt"
	"time"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Anonymous submissions are public, so one form can add at most this many
// notification rows per user per hour: the inbox and the digest email stay
// bounded.
// shortcut: fixed cap, make it configurable if busy forms legitimately need more
const maxResponseNotificationsPerFormPerHour = 20

// NotifyFormResponse records a notification for the form owner and for each
// extra recipient (matched by the form's notification rules), and queues an
// email when the form and the user's preferences allow it. Best-effort: a
// failure never affects the saved response.
func NotifyFormResponse(ctx context.Context, queries *repository.Queries, form repository.Form, responseID string, extraRecipients []uuid.UUID) {
	recipients := append([]uuid.UUID{form.CreatedByID}, extraRecipients...)

	seen := map[uuid.UUID]bool{}
	for _, userID := range recipients {
		if seen[userID] {
			continue
		}
		seen[userID] = true
		notifyUserOfFormResponse(ctx, queries, form, userID, responseID)
	}
}

func notifyUserOfFormResponse(ctx context.Context, queries *repository.Queries, form repository.Form, userID uuid.UUID, responseID string) {
	user, err := queries.GetUserById(ctx, userID)
	if err != nil {
		return
	}

	// a removed member must stop hearing about the workspace immediately
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      user.ID,
		WorkspaceID: form.WorkspaceID,
	})
	if err != nil || !member {
		return
	}

	recent, err := queries.CountRecentFormResponseNotifications(ctx, repository.CountRecentFormResponseNotificationsParams{
		UserID:      user.ID,
		WorkspaceID: form.WorkspaceID,
		EntityID:    pgtype.UUID{Bytes: form.ID, Valid: true},
		Category:    FormResponseCategory,
		CreatedAt:   pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true},
	})
	if err != nil || recent >= maxResponseNotificationsPerFormPerHour {
		return
	}

	stored, err := queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
		UserID:      user.ID,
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
		UserID:       user.ID,
		Category:     FormResponseCategory,
		Title:        i18n.ToLocalStringInLang(user.Locale, "New response to {{.Form}}", map[string]interface{}{"Form": form.Title}),
		Body:         i18n.ToLocalStringInLang(user.Locale, "You received a new response on your form.", nil),
		Link:         fmt.Sprintf("/app/%s/forms/%s/responses?response=%s", form.WorkspaceID, form.ID, responseID),
		EntityID:     pgtype.UUID{Bytes: form.ID, Valid: true},
		SubjectID:    &subjectID,
		InApp:        inApp,
		PendingEmail: email,
	}); err != nil {
		go utils.LogError(
			notify_form_response,
			user.Email,
			form.WorkspaceID,
			repository.FormResponsesObjectType,
			repository.LogData{"error": "could not create response notification: " + err.Error(), "form_id": form.ID.String()},
		)
	}
}
