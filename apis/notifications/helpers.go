package notifications

import (
	notificationservice "bizMate/services/notifications"
)

const FormResponseCategory = "form_response"
const WorkflowCategory = notificationservice.WorkflowCategory

const notify_form_response = "notify_form_response"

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
