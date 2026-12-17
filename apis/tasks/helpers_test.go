package tasks

import (
	"bizMate/httpx"
	taskservice "bizMate/services/tasks"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNormalizeTaskStatus(t *testing.T) {
	for _, test := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "todo", true},
		{"todo", "todo", true},
		{"in_progress", "in_progress", true},
		{" done ", "done", true},
		{"canceled", "canceled", true},
		{"archived", "", false},
	} {
		got, ok := taskservice.NormalizeTaskStatus(test.in)
		if got != test.want || ok != test.ok {
			t.Errorf("taskservice.NormalizeTaskStatus(%q) = %q, %v; want %q, %v", test.in, got, ok, test.want, test.ok)
		}
	}
}

func TestNormalizeTaskPriority(t *testing.T) {
	for _, test := range []struct {
		in   int16
		want int16
		ok   bool
	}{
		{0, 0, true},
		{4, 4, true},
		{5, 0, false},
		{-1, 0, false},
	} {
		got, ok := taskservice.NormalizeTaskPriority(test.in)
		if got != test.want || ok != test.ok {
			t.Errorf("taskservice.NormalizeTaskPriority(%d) = %d, %v; want %d, %v", test.in, got, ok, test.want, test.ok)
		}
	}
}

func TestNormalizeTaskTitle(t *testing.T) {
	if title, ok := taskservice.NormalizeTaskTitle("  Ship it  "); !ok || title != "Ship it" {
		t.Fatalf("title = %q, %v; want trimmed and valid", title, ok)
	}
	if _, ok := taskservice.NormalizeTaskTitle("   "); ok {
		t.Fatal("blank title must be rejected")
	}
	long := make([]rune, taskservice.MaxTaskTitleLength+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, ok := taskservice.NormalizeTaskTitle(string(long)); ok {
		t.Fatal("overlong title must be rejected")
	}
}

func TestParseTaskDate(t *testing.T) {
	from, err := parseTaskDate("2026-12-10", false)
	if err != nil || !from.Valid || !from.Time.Equal(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("date-only lower bound = %v, %v", from, err)
	}
	to, err := parseTaskDate("2026-12-10", true)
	if err != nil || !to.Valid || to.Time.Day() != 10 || to.Time.Hour() != 23 {
		t.Fatalf("date-only upper bound must cover the whole day, got %v, %v", to, err)
	}
	exact, err := parseTaskDate("2026-12-10T12:30:00Z", true)
	if err != nil || !exact.Time.Equal(time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)) {
		t.Fatalf("RFC3339 must be kept exact, got %v, %v", exact, err)
	}
	if empty, err := parseTaskDate("", false); err != nil || empty.Valid {
		t.Fatalf("empty input = %v, %v; want invalid pg value", empty, err)
	}
	if _, err := parseTaskDate("tomorrow", false); err == nil {
		t.Fatal("garbage date must be rejected")
	}
}

func TestNormalizeSavedViewFilters(t *testing.T) {
	if filters, ok := normalizeSavedViewFilters(""); !ok || filters != "{}" {
		t.Fatalf("empty = %q, %v; want {}", filters, ok)
	}
	if filters, ok := normalizeSavedViewFilters(` {"status":"todo"} `); !ok || filters != `{"status":"todo"}` {
		t.Fatalf("valid = %q, %v", filters, ok)
	}
	if _, ok := normalizeSavedViewFilters("{not json"); ok {
		t.Fatal("invalid JSON must be rejected")
	}
	tooLong := `{"search":"` + string(make([]byte, maxSavedViewFiltersLength)) + `"}`
	if _, ok := normalizeSavedViewFilters(tooLong); ok {
		t.Fatal("overlong filters must be rejected")
	}
}

func TestSplitCsvList(t *testing.T) {
	got := splitCsvList(" a@x.com; ;b@x.com ")
	if len(got) != 2 || got[0] != "a@x.com" || got[1] != "b@x.com" {
		t.Fatalf("split = %v, want [a@x.com b@x.com]", got)
	}
	if len(splitCsvList("")) != 0 {
		t.Fatal("empty input must produce no values")
	}
}

func TestParsePagination(t *testing.T) {
	for _, test := range []struct {
		query string
		page  int32
		limit int32
	}{
		{"", 1, 10},
		{"?page=3&limit=25", 3, 25},
		{"?page=0&limit=0", 1, 10},
		{"?limit=500", 1, 100},
		{"?page=abc&limit=xyz", 1, 10},
	} {
		page, limit := httpx.ParsePagination(httptest.NewRequest(http.MethodGet, "/tasks"+test.query, nil), 100)
		if page != test.page || limit != test.limit {
			t.Errorf("parsePagination(%q) = %d, %d; want %d, %d", test.query, page, limit, test.page, test.limit)
		}
	}
}
