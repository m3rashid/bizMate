package forms

import (
	"strings"
	"time"
)

// Form setting bounds shared by the HTTP handlers (contract tags) and the agent tools.
const (
	MinFormTitleLength           = 5
	MaxFormTitleLength           = 50
	MaxFormDescriptionLength     = 50
	MaxFormThankYouMessageLength = 500
	MaxFormResponses             = 1_000_000
)

// NormalizeFormTitle trims and bounds a form title.
func NormalizeFormTitle(title string) (string, bool) {
	title = strings.TrimSpace(title)
	length := len([]rune(title))
	if length < MinFormTitleLength || length > MaxFormTitleLength {
		return "", false
	}
	return title, true
}

// ResponseStatuses are the review states a form response can be in.
var ResponseStatuses = []string{"new", "reviewed", "archived"}

func NormalizeResponseStatus(status string) (string, bool) {
	status = strings.TrimSpace(status)
	for _, known := range ResponseStatuses {
		if known == status {
			return status, true
		}
	}
	return "", false
}

// ParseResponseFilterTime accepts RFC3339 or YYYY-MM-DD; a date-only upper bound covers the whole day, not midnight.
func ParseResponseFilterTime(raw string, isUpperBound bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, err
	}
	if isUpperBound {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return &parsed, nil
}
