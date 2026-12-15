package contracts

import (
	"time"

	"github.com/google/uuid"
)

// DashboardFormCounts is the active/inactive split of workspace forms.
type DashboardFormCounts struct {
	Active   int64 `json:"active"`
	Inactive int64 `json:"inactive"`
}

// DashboardTaskPreview is one of this week's tasks shown on the dashboard.
type DashboardTaskPreview struct {
	ID      uuid.UUID  `json:"id"`
	Title   string     `json:"title"`
	Status  string     `json:"status"`
	DueDate *time.Time `json:"due_date"`
}

// DashboardTaskSummary is the signed-in user's own work: open tasks, what is
// due this week, what is already late, and the first few of this week's tasks.
type DashboardTaskSummary struct {
	Open        int64                  `json:"open"`
	DueThisWeek int64                  `json:"dueThisWeek"`
	Overdue     int64                  `json:"overdue"`
	ThisWeek    []DashboardTaskPreview `json:"thisWeek"`
}

// DashboardResponse is the workspace home payload.
type DashboardResponse struct {
	Form  DashboardFormCounts  `json:"form"`
	Users int64                `json:"users"`
	Tasks DashboardTaskSummary `json:"tasks"`
}
