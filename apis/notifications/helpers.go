package notifications

import (
	"bizMate/repository"
	notificationservice "bizMate/services/notifications"
)

const FormResponseCategory = "form_response"
const WorkflowCategory = notificationservice.WorkflowCategory

const notify_form_response = "notify_form_response"

// NotificationCategories is every category a user can configure.
var NotificationCategories = []string{FormResponseCategory, notificationservice.TaskAssignedCategory, notificationservice.TaskCommentCategory, notificationservice.TaskDueCategory, CalendarEventCategory, WorkflowCategory, notificationservice.AgentCategory}

type NotificationPreference struct {
	Category string `json:"category"`
	InApp    bool   `json:"in_app"`
	Email    bool   `json:"email"`
}

// resolveNotificationDelivery returns the media a user wants for a category.
// A missing row falls back to both in-app and email.
func resolveNotificationDelivery(stored []repository.NotificationPreference, category string) (inApp, email bool) {
	return notificationservice.ResolveNotificationDelivery(stored, category)
}

func isNotificationCategory(category string) bool {
	for _, known := range NotificationCategories {
		if known == category {
			return true
		}
	}
	return false
}
