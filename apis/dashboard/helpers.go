package dashboard

import (
	"time"
)

// currentWeekRange returns [start of the current week, start of the next one),
// weeks starting on Sunday like the calendar.
func currentWeekRange(now time.Time) (time.Time, time.Time) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start = start.AddDate(0, 0, -int(start.Weekday()))
	return start, start.AddDate(0, 0, 7)
}
