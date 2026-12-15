package contracts

import (
	"time"

	"bizMate/repository"
)

// Activity is one workspace activity-log entry.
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

func ActivityFromLog(entry repository.Log) Activity {
	return Activity{
		ID:          entry.ID.Hex(),
		Time:        entry.Time,
		UserEmail:   entry.UserEmail,
		LogLevel:    int(entry.LogLevel),
		WorkspaceID: entry.WorkspaceID,
		ObjectType:  entry.ObjectType,
		Code:        entry.Code,
		Data:        entry.Data,
	}
}

func ActivitiesFromLogs(entries []repository.Log) []Activity {
	out := make([]Activity, 0, len(entries))
	for _, entry := range entries {
		out = append(out, ActivityFromLog(entry))
	}
	return out
}
