package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// Notification is one in-app notification row.
type Notification struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	UserID      uuid.UUID  `json:"user_id"`
	Category    string     `json:"category"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Link        string     `json:"link"`
	EntityID    *string    `json:"entity_id"`
	SubjectID   *string    `json:"subject_id"`
	InApp       bool       `json:"in_app"`
	ReadAt      *time.Time `json:"read_at"`
	EmailedAt   *time.Time `json:"emailed_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func NotificationFromModel(notification repository.Notification) Notification {
	return Notification{
		ID:          notification.ID,
		WorkspaceID: notification.WorkspaceID,
		UserID:      notification.UserID,
		Category:    notification.Category,
		Title:       notification.Title,
		Body:        notification.Body,
		Link:        notification.Link,
		EntityID:    optionalUUID(notification.EntityID),
		SubjectID:   notification.SubjectID,
		InApp:       notification.InApp,
		ReadAt:      optionalTime(notification.ReadAt),
		EmailedAt:   optionalTime(notification.EmailedAt),
		CreatedAt:   notification.CreatedAt.Time,
	}
}

func NotificationsFromModels(notifications []repository.Notification) []Notification {
	out := make([]Notification, 0, len(notifications))
	for _, notification := range notifications {
		out = append(out, NotificationFromModel(notification))
	}
	return out
}

// NotificationPreference is one category's delivery choice.
type NotificationPreference struct {
	Category string `json:"category"`
	InApp    bool   `json:"in_app"`
	Email    bool   `json:"email"`
}

// UpdateNotificationPreferenceReqBody is the request to change one
// notification category's delivery channels.
type UpdateNotificationPreferenceReqBody struct {
	Category string `json:"category" validate:"required"`
	InApp    *bool  `json:"in_app" validate:"required"`
	Email    *bool  `json:"email" validate:"required"`
}
