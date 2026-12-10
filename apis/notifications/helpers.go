package notifications

import "bizMate/repository"

const FormResponseCategory = "form_response"
const WorkflowCategory = "workflow"

const notify_form_response = "notify_form_response"

// NotificationCategories is every category a user can configure.
var NotificationCategories = []string{FormResponseCategory, TaskAssignedCategory, TaskCommentCategory, TaskDueCategory, CalendarEventCategory, WorkflowCategory}

type NotificationPreference struct {
	Category string `json:"category"`
	InApp    bool   `json:"in_app"`
	Email    bool   `json:"email"`
}

// resolveNotificationDelivery returns the media a user wants for a category.
// A missing row falls back to both in-app and email.
func resolveNotificationDelivery(stored []repository.NotificationPreference, category string) (inApp, email bool) {
	for _, pref := range stored {
		if pref.Category == category {
			return pref.InApp, pref.Email
		}
	}
	return true, true
}

func isNotificationCategory(category string) bool {
	for _, known := range NotificationCategories {
		if known == category {
			return true
		}
	}
	return false
}
