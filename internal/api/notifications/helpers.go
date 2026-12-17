package notifications

import (
	notificationservice "bizMate/internal/services/notifications"
)

const FormResponseCategory = notificationservice.FormResponseCategory
const CalendarEventCategory = notificationservice.CalendarEventCategory
const WorkflowCategory = notificationservice.WorkflowCategory

// NotificationCategories is every category a user can configure.
var NotificationCategories = notificationservice.Categories

func isNotificationCategory(category string) bool {
	return notificationservice.IsCategory(category)
}
