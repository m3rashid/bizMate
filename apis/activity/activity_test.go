package activity

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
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

func TestParseActivityFilters(t *testing.T) {
	request := func(rawQuery string) *http.Request {
		return httptest.NewRequest(http.MethodGet, "/?"+rawQuery, nil)
	}

	filters, err := parseActivityFilters(request("userEmail=a@b.co&objectType=task&code=create&agentId=agent-1&logLevel=2&from=2026-01-02&to=2026-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if filters.UserEmail != "a@b.co" || filters.ObjectType != "task" || filters.Code != "create" || filters.AgentID != "agent-1" {
		t.Fatalf("unexpected filters: %+v", filters)
	}
	if filters.LogLevel == nil || *filters.LogLevel != repository.LogLevelError {
		t.Fatalf("log level = %v, want error", filters.LogLevel)
	}
	if filters.From == nil || !filters.From.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("from = %v, want start of day", filters.From)
	}
	if filters.To == nil || !filters.To.Equal(time.Date(2026, 1, 2, 23, 59, 59, 999999999, time.UTC)) {
		t.Fatalf("to = %v, want end of day", filters.To)
	}

	for _, rawQuery := range []string{"logLevel=abc", "logLevel=9", "from=yesterday"} {
		if _, err := parseActivityFilters(request(rawQuery)); err == nil {
			t.Errorf("%s: expected an error", rawQuery)
		}
	}
}

func TestSetupHTTPRejectsUnauthenticatedRequests(t *testing.T) {
	originalEnv := utils.Env
	isProduction := false
	utils.Env = utils.Environment{IsProduction: &isProduction}
	t.Cleanup(func() { utils.Env = originalEnv })

	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/activity", mux)

	for _, path := range []string{
		"/api/" + uuid.NewString() + "/activity/all",
		"/api/" + uuid.NewString() + "/activity/export",
		"/api/" + uuid.NewString() + "/activity/user/a@b.co/all",
	} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s status = %d, want %d", path, recorder.Code, http.StatusUnauthorized)
		}
	}
}
