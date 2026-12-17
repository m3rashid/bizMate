package notifications

import (
	notificationservice "bizMate/internal/services/notifications"
)

const FormResponseCategory = notificationservice.FormResponseCategory
const CalendarEventCategory = notificationservice.CalendarEventCategory
const WorkflowCategory = notificationservice.WorkflowCategory

// NotificationCategories is every category a user can configure.
var NotificationCategories = []string{FormResponseCategory, notificationservice.TaskAssignedCategory, notificationservice.TaskCommentCategory, notificationservice.TaskDueCategory, CalendarEventCategory, WorkflowCategory, notificationservice.AgentCategory}

func isNotificationCategory(category string) bool {
	for _, known := range NotificationCategories {
		if known == category {
			return true
		}
	}
	return false
}
