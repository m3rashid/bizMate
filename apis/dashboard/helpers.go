package dashboard

import (
	"time"

	"github.com/google/uuid"
)

type FormResponse struct {
	Active   int64 `json:"active"`
	Inactive int64 `json:"inactive"`
}

type DashboardResponse struct {
	Form  FormResponse        `json:"form"`
	Users int64               `json:"users"`
	Tasks TaskSummaryResponse `json:"tasks"`
}

// TaskSummaryResponse is the signed-in user's own work: open tasks, what is
// due this week, what is already late, and the first few of this week's tasks.
type TaskSummaryResponse struct {
	Open        int64         `json:"open"`
	DueThisWeek int64         `json:"dueThisWeek"`
	Overdue     int64         `json:"overdue"`
	ThisWeek    []TaskPreview `json:"thisWeek"`
}

type TaskPreview struct {
	ID      uuid.UUID  `json:"id"`
	Title   string     `json:"title"`
	Status  string     `json:"status"`
	DueDate *time.Time `json:"due_date"`
}

// currentWeekRange returns [start of the current week, start of the next one),
// weeks starting on Sunday like the calendar.
func currentWeekRange(now time.Time) (time.Time, time.Time) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start = start.AddDate(0, 0, -int(start.Weekday()))
	return start, start.AddDate(0, 0, 7)
}
