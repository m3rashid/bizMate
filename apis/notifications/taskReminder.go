package notifications

import (
	"context"
	"time"

	"bizMate/repository"
	notificationservice "bizMate/services/notifications"
	"bizMate/utils"

	"github.com/jackc/pgx/v5/pgtype"
)

const taskReminderInterval = 15 * time.Minute
const taskDueSoonWindow = 24 * time.Hour

// StartTaskReminderWorker sends due-soon and overdue notices. The claim row
// makes each notice once per task, user and kind, so the tick can repeat.
func StartTaskReminderWorker() {
	go func() {
		ticker := time.NewTicker(taskReminderInterval)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := utils.GetPostgresDB()
			if err != nil {
				continue
			}
			SendTaskDueReminders(context.Background(), repository.New(pgConn), time.Now())
		}
	}()
}

func SendTaskDueReminders(ctx context.Context, queries *repository.Queries, now time.Time) {
	tasks, err := queries.ListTasksDueForReminder(ctx, pgtype.Timestamptz{Time: now.Add(taskDueSoonWindow), Valid: true})
	if err != nil {
		return
	}

	for _, task := range tasks {
		if !task.DueDate.Valid {
			continue
		}
		kind := taskReminderKind(now, task.DueDate.Time)
		assignees, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{
			TaskID:      task.ID,
			WorkspaceID: task.WorkspaceID,
		})
		if err != nil {
			continue
		}

		for _, assignee := range assignees {
			claimed, err := queries.ClaimTaskReminder(ctx, repository.ClaimTaskReminderParams{
				TaskID: task.ID,
				UserID: assignee.ID,
				Kind:   kind,
			})
			if err != nil || claimed == 0 {
				continue
			}

			titleKey, bodyKey := "{{.Task}} is due soon", "This task is due in the next 24 hours."
			if kind == "overdue" {
				titleKey, bodyKey = "{{.Task}} is overdue", "This task is past its due date."
			}
			notificationservice.SendTaskNotification(ctx, queries, notificationservice.TaskNotification{
				WorkspaceID: task.WorkspaceID,
				UserID:      assignee.ID,
				Category:    notificationservice.TaskDueCategory,
				TitleKey:    titleKey,
				BodyKey:     bodyKey,
				Data:        map[string]interface{}{"Task": task.Title},
				Link:        notificationservice.TaskLink(task.WorkspaceID, task.ID),
				EntityID:    task.ID,
			})
		}
	}
}

func taskReminderKind(now, due time.Time) string {
	if due.Before(now) {
		return "overdue"
	}
	return "due_soon"
}
