package activity

import (
	"testing"
	"time"

	"bizMate/repository"
)

func TestActivityCsvRowNeutralizesFormulaColumns(t *testing.T) {
	when := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)
	row := activityCsvRow(repository.Log{
		Time:       when,
		UserEmail:  "=HYPERLINK(\"http://evil\")",
		LogLevel:   repository.LogLevelWarning,
		ObjectType: "+workspace",
		Code:       "-delete",
		Data:       repository.LogData{"note": "@SUM(A1:A2)"},
	})

	want := []string{
		when.Format(time.RFC3339), // a timestamp cannot start a formula
		`'=HYPERLINK("http://evil")`,
		"warning",
		"'+workspace",
		"'-delete",
		`{"note":"@SUM(A1:A2)"}`, // JSON always starts with {, so it needs no prefix
	}
	if len(row) != len(want) {
		t.Fatalf("row has %d columns, want %d", len(row), len(want))
	}
	for index := range want {
		if row[index] != want[index] {
			t.Errorf("column %d = %q, want %q", index, row[index], want[index])
		}
	}
}

func TestLogLevelName(t *testing.T) {
	for level, want := range map[repository.LogLevel]string{
		repository.LogLevelInfo:    "info",
		repository.LogLevelWarning: "warning",
		repository.LogLevelError:   "error",
	} {
		if got := logLevelName(level); got != want {
			t.Errorf("logLevelName(%d) = %q, want %q", level, got, want)
		}
	}
}
