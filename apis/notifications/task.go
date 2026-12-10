package notifications

import (
	"context"
	"fmt"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const TaskAssignedCategory = "task_assigned"
const TaskCommentCategory = "task_comment"
const TaskDueCategory = "task_due"

const notify_task = "notify_task"

// taskNotification is one inbox row to create, localized for its recipient.
type taskNotification struct {
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	Category    string
	TitleKey    string
	BodyKey     string
	Data        map[string]interface{}
	Link        string
	EntityID    uuid.UUID
	SubjectID   *string
}

// sendTaskNotification respects the recipient's per-category preferences and
// drops a removed member. Best-effort: failures never affect the task itself.
func sendTaskNotification(ctx context.Context, queries *repository.Queries, notification taskNotification) {
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      notification.UserID,
		WorkspaceID: notification.WorkspaceID,
	})
	if err != nil || !member {
		return
	}

	user, err := queries.GetUserById(ctx, notification.UserID)
	if err != nil {
		return
	}

	stored, err := queries.GetNotificationPreferences(ctx, repository.GetNotificationPreferencesParams{
		UserID:      notification.UserID,
		WorkspaceID: notification.WorkspaceID,
	})
	if err != nil {
		return
	}
	inApp, email := resolveNotificationDelivery(stored, notification.Category)
	if !inApp && !email {
		return
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return
	}

	if _, err := queries.CreateNotification(ctx, repository.CreateNotificationParams{
		ID:           id,
		WorkspaceID:  notification.WorkspaceID,
		UserID:       notification.UserID,
		Category:     notification.Category,
		Title:        i18n.ToLocalStringInLang(user.Locale, notification.TitleKey, notification.Data),
		Body:         i18n.ToLocalStringInLang(user.Locale, notification.BodyKey, notification.Data),
		Link:         notification.Link,
		EntityID:     pgtype.UUID{Bytes: notification.EntityID, Valid: true},
		SubjectID:    notification.SubjectID,
		InApp:        inApp,
		PendingEmail: email,
	}); err != nil {
		go utils.LogError(
			notify_task,
			user.Email,
			notification.WorkspaceID,
			repository.TaskObjectType,
			repository.LogData{"error": "could not create task notification: " + err.Error(), "task_id": notification.EntityID.String()},
		)
	}
}

func taskLink(workspaceId, taskId uuid.UUID) string {
	return fmt.Sprintf("/app/%s/tasks?task=%s", workspaceId, taskId)
}

// taskRecipients is everyone involved in a task: its assignees and creator,
// de-duplicated, without the person who caused the notification.
func taskRecipients(task repository.Task, assigneeIds []uuid.UUID, exclude uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	recipients := make([]uuid.UUID, 0, len(assigneeIds)+1)
	for _, id := range append(assigneeIds, task.CreatedByID) {
		if id == exclude || seen[id] {
			continue
		}
		seen[id] = true
		recipients = append(recipients, id)
	}
	return recipients
}

// NotifyTaskAssigned tells each newly assigned member, not the person who
// assigned them.
func NotifyTaskAssigned(ctx context.Context, queries *repository.Queries, task repository.Task, actorId uuid.UUID, assigneeIds []uuid.UUID) {
	for _, assigneeId := range assigneeIds {
		if assigneeId == actorId {
			continue
		}
		sendTaskNotification(ctx, queries, taskNotification{
			WorkspaceID: task.WorkspaceID,
			UserID:      assigneeId,
			Category:    TaskAssignedCategory,
			TitleKey:    "You were assigned to {{.Task}}",
			BodyKey:     "Open the task to see what needs doing.",
			Data:        map[string]interface{}{"Task": task.Title},
			Link:        taskLink(task.WorkspaceID, task.ID),
			EntityID:    task.ID,
		})
	}
}

// NotifyTaskComment tells the assignees and the creator about a comment,
// except the author.
func NotifyTaskComment(ctx context.Context, queries *repository.Queries, task repository.Task, actorId uuid.UUID, assigneeIds []uuid.UUID, commentId uuid.UUID) {
	subjectID := commentId.String()
	for _, recipientId := range taskRecipients(task, assigneeIds, actorId) {
		sendTaskNotification(ctx, queries, taskNotification{
			WorkspaceID: task.WorkspaceID,
			UserID:      recipientId,
			Category:    TaskCommentCategory,
			TitleKey:    "New comment on {{.Task}}",
			BodyKey:     "Someone commented on a task you are involved in.",
			Data:        map[string]interface{}{"Task": task.Title},
			Link:        taskLink(task.WorkspaceID, task.ID),
			EntityID:    task.ID,
			SubjectID:   &subjectID,
		})
	}
}
