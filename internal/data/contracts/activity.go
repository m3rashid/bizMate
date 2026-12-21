package contracts

import (
	"time"

	"bizMate/internal/data/repository"
)

type Activity struct {
	ID          string                 `json:"id"`
	Time        time.Time              `json:"time"`
	UserEmail   string                 `json:"userEmail"`
	LogLevel    int                    `json:"logLevel"`
	WorkspaceID string                 `json:"workspaceId"`
	ObjectType  string                 `json:"objectType"`
	Code        string                 `json:"code"`
	Data        map[string]interface{} `json:"data"`
}

func ActivityFromLog(entry repository.ActivityLog) Activity {
	return Activity{
		ID:          entry.ID.String(),
		Time:        entry.Time.Time,
		UserEmail:   entry.UserEmail,
		LogLevel:    int(entry.LogLevel),
		WorkspaceID: entry.WorkspaceID.String(),
		ObjectType:  entry.ObjectType,
		Code:        entry.Code,
		Data:        entry.Data,
	}
}

func ActivitiesFromLogs(entries []repository.ActivityLog) []Activity {
	out := make([]Activity, 0, len(entries))
	for _, entry := range entries {
		out = append(out, ActivityFromLog(entry))
	}
	return out
}
