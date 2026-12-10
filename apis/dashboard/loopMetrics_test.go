package dashboard

import (
	"testing"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestBuildLoopHealth(t *testing.T) {
	createdA := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	createdB := createdA.Add(48 * time.Hour)
	formA := repository.ListWorkspaceFormTimesRow{
		ID:            uuid.New(),
		CreatedAt:     pgtype.Timestamptz{Time: createdA, Valid: true},
		FirstViewedAt: pgtype.Timestamptz{Time: createdA.Add(2 * time.Hour), Valid: true},
	}
	formB := repository.ListWorkspaceFormTimesRow{
		ID:        uuid.New(),
		CreatedAt: pgtype.Timestamptz{Time: createdB, Valid: true},
		// exactly 24h still counts as viewed within the window
		FirstViewedAt: pgtype.Timestamptz{Time: createdB.Add(24 * time.Hour), Valid: true},
	}
	formC := repository.ListWorkspaceFormTimesRow{ID: uuid.New(), CreatedAt: pgtype.Timestamptz{Time: createdA, Valid: true}}

	loop := buildLoopHealth(
		[]repository.ListWorkspaceFormTimesRow{formA, formB, formC},
		[]repository.FirstFormEvent{
			{FormID: formA.ID.String(), FirstAt: createdA.Add(4 * time.Hour)},
			{FormID: formB.ID.String(), FirstAt: createdB.Add(2 * time.Hour)},
		},
		repository.FormResponseTriageStats{Total: 4, Triaged: 1},
	)

	if loop.FormsShared != 3 || loop.FormsViewedWithin24h != 2 {
		t.Fatalf("forms = %d, viewed = %d; want 3 and 2", loop.FormsShared, loop.FormsViewedWithin24h)
	}
	if loop.ViewRate != 66.7 {
		t.Fatalf("view rate = %v, want 66.7", loop.ViewRate)
	}
	if loop.AvgTimeToFirstResponseSeconds == nil || *loop.AvgTimeToFirstResponseSeconds != int64((3*time.Hour).Seconds()) {
		t.Fatalf("average time to first response = %v, want 3h", loop.AvgTimeToFirstResponseSeconds)
	}
	if loop.Responses != 4 || loop.ResponsesActedOn != 1 || loop.ActedOnRate != 25 {
		t.Fatalf("triage = %d/%d (%v%%), want 1/4 (25%%)", loop.ResponsesActedOn, loop.Responses, loop.ActedOnRate)
	}
}

func TestBuildLoopHealthWithNoData(t *testing.T) {
	loop := buildLoopHealth(nil, nil, repository.FormResponseTriageStats{})
	if loop.FormsShared != 0 || loop.ViewRate != 0 || loop.ActedOnRate != 0 || loop.AvgTimeToFirstResponseSeconds != nil {
		t.Fatalf("empty loop = %+v, want zero values and no average", loop)
	}
}

func TestCurrentWeekRangeStartsOnSunday(t *testing.T) {
	// Thursday 10 Dec 2026
	now := time.Date(2026, 12, 10, 15, 30, 0, 0, time.UTC)
	start, end := currentWeekRange(now)
	if start != time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("week start = %v, want Sunday 6 Dec", start)
	}
	if end != time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("week end = %v, want next Sunday", end)
	}
}
