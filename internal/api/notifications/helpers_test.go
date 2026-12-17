package notifications

import (
	"testing"

	"bizMate/internal/data/repository"
	notificationservice "bizMate/internal/services/notifications"
)

func TestResolveNotificationDelivery(t *testing.T) {
	t.Run("defaults to both media when nothing is stored", func(t *testing.T) {
		inApp, email := notificationservice.ResolveNotificationDelivery(nil, FormResponseCategory)
		if !inApp || !email {
			t.Fatalf("default delivery = (%v, %v), want (true, true)", inApp, email)
		}
	})

	t.Run("uses the stored row for the category", func(t *testing.T) {
		stored := []repository.NotificationPreference{
			{Category: "other", InApp: true, Email: false},
			{Category: FormResponseCategory, InApp: false, Email: true},
		}
		inApp, email := notificationservice.ResolveNotificationDelivery(stored, FormResponseCategory)
		if inApp || !email {
			t.Fatalf("stored delivery = (%v, %v), want (false, true)", inApp, email)
		}
	})

	t.Run("ignores rows of other categories", func(t *testing.T) {
		stored := []repository.NotificationPreference{{Category: "other", InApp: false, Email: false}}
		inApp, email := notificationservice.ResolveNotificationDelivery(stored, FormResponseCategory)
		if !inApp || !email {
			t.Fatalf("delivery = (%v, %v), want defaults (true, true)", inApp, email)
		}
	})
}

func TestIsNotificationCategory(t *testing.T) {
	if !isNotificationCategory(FormResponseCategory) {
		t.Fatal("form_response should be a known category")
	}
	if isNotificationCategory("unknown") {
		t.Fatal("unknown should not be a known category")
	}
}
