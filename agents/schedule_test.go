package agents

import (
	"testing"
	"time"
)

func TestParseSchedule(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		spec    string
		want    time.Time
		wantErr bool
	}{
		{spec: "every 30m", want: now.Add(30 * time.Minute)},
		{spec: "every 2h", want: now.Add(2 * time.Hour)},
		{spec: "Every 15M", want: now.Add(15 * time.Minute)},
		{spec: " daily 09:00 ", want: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)},
		{spec: "daily 11:30", want: time.Date(2026, 12, 14, 11, 30, 0, 0, time.UTC)},
		{spec: "every 0m", wantErr: true},
		{spec: "every 10s", wantErr: true},
		{spec: "weekly monday", wantErr: true},
		{spec: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			got, err := ParseSchedule(tt.spec, now)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseSchedule(%q) = %v, want error", tt.spec, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSchedule(%q) error = %v", tt.spec, err)
			}
			if !got.Equal(tt.want) {
				t.Fatalf("ParseSchedule(%q) = %v, want %v", tt.spec, got, tt.want)
			}
		})
	}
}

// Across a DST change the wall clock must stay at HH:MM, not drift by an hour.
func TestParseScheduleKeepsWallClockAcrossDST(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("timezone database unavailable")
	}
	now := time.Date(2026, 3, 7, 10, 0, 0, 0, location) // day before spring forward

	got, err := ParseSchedule("daily 09:00", now)
	if err != nil {
		t.Fatalf("ParseSchedule() error = %v", err)
	}
	want := time.Date(2026, 3, 8, 9, 0, 0, 0, location)
	if !got.Equal(want) {
		t.Fatalf("ParseSchedule() = %v, want %v", got, want)
	}
}
