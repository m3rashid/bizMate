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
