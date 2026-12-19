package model

import "strings"

var ProjectStatuses = []string{"active", "paused", "completed", "archived"}

func NormalizeProjectStatus(status string) (string, bool) {
	status = strings.TrimSpace(status)
	if status == "" {
		return "active", true
	}
	for _, known := range ProjectStatuses {
		if known == status {
			return status, true
		}
	}
	return "", false
}

func NormalizeProjectName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 150 {
		return "", false
	}
	return name, true
}
