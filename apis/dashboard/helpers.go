package dashboard

import (
	"time"

	"github.com/google/uuid"
)

type FormResponse struct {
	Active   int64 `json:"active"`
	Inactive int64 `json:"inactive"`
}

// ActivationResponse is the onboarding funnel of one workspace. Activation is
// defined as receiving the first form response: a workspace that gets one has
// completed the register → workspace → invite → response journey.
type ActivationResponse struct {
	Members         int64      `json:"members"`
	PendingInvites  int64      `json:"pendingInvites"`
	Forms           int64      `json:"forms"`
	Responses       int64      `json:"responses"`
	Activated       bool       `json:"activated"`
	FirstResponseAt *time.Time `json:"firstResponseAt"`
}

type DashboardResponse struct {
	Form       FormResponse        `json:"form"`
	Users      int64               `json:"users"`
	Activation ActivationResponse  `json:"activation"`
	Loop       LoopHealthResponse  `json:"loop"`
	Tasks      TaskSummaryResponse `json:"tasks"`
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

// LoopHealthResponse is the share → view → response → triage loop.
// ViewRate is the share of forms viewed within 24h of creation, ActedOnRate the
// share of responses the owner triaged, and AvgTimeToFirstResponseSeconds the
// average wait between creating a form and its first response.
type LoopHealthResponse struct {
	FormsShared                   int     `json:"formsShared"`
	FormsViewedWithin24h          int     `json:"formsViewedWithin24h"`
	ViewRate                      float64 `json:"viewRate"`
	AvgTimeToFirstResponseSeconds *int64  `json:"avgTimeToFirstResponseSeconds"`
	Responses                     int64   `json:"responses"`
	ResponsesActedOn              int64   `json:"responsesActedOn"`
	ActedOnRate                   float64 `json:"actedOnRate"`
}
