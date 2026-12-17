package forms

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
)

func TestNormalizeFormTitle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		title string
		want  string
		ok    bool
	}{
		{name: "keeps a real title", title: "Quarterly report", want: "Quarterly report", ok: true},
		{name: "trims surrounding space", title: "  Leave request  ", want: "Leave request", ok: true},
		{name: "rejects an empty title", title: "", want: "", ok: false},
		{name: "rejects a whitespace-only title", title: "     ", want: "", ok: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := normalizeFormTitle(tc.title)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("normalizeFormTitle(%q) = %q, %v; want %q, %v", tc.title, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestCreateFormRequiresAtLeastOneElement(t *testing.T) {
	validate := validator.New()
	req := contracts.CreateFormWithBodyReqBody{Title: "A valid title", SubmitText: "Submit", CancelText: "Cancel"}

	if err := validate.Struct(req); err == nil {
		t.Fatal("a form without elements must be rejected at creation")
	}

	req.FormBody = repository.FormBody{
		{ID: "el-1", Name: repository.Input, Props: map[string]interface{}{"name": "name", "label": "Name"}},
	}
	if err := validate.Struct(req); err != nil {
		t.Fatalf("a form with one element must be accepted, got %v", err)
	}
}

func TestParseResponseFilterTime(t *testing.T) {
	if got, err := parseResponseFilterTime("", true); err != nil || got != nil {
		t.Fatalf("empty filter = %v, %v; want nil, nil", got, err)
	}

	exact, err := parseResponseFilterTime("2026-12-09T10:00:00Z", false)
	if err != nil || !exact.Equal(mustTime(t, "2026-12-09T10:00:00Z")) {
		t.Fatalf("RFC3339 filter = %v, %v", exact, err)
	}

	upper, err := parseResponseFilterTime("2026-12-09", true)
	if err != nil || upper.Format("2006-01-02 15:04:05") != "2026-12-09 23:59:59" {
		t.Fatalf("date-only upper bound = %v, %v; want end of day", upper, err)
	}

	lower, err := parseResponseFilterTime("2026-12-09", false)
	if err != nil || !lower.Equal(mustTime(t, "2026-12-09T00:00:00Z")) {
		t.Fatalf("date-only lower bound = %v, %v; want start of day", lower, err)
	}

	if _, err := parseResponseFilterTime("09-12-2026", false); err == nil {
		t.Fatal("a malformed date must be rejected")
	}
}

func TestFormFieldNamesWalksNestedElements(t *testing.T) {
	names := formFieldNames(repository.FormBody{
		{ID: "a", Name: repository.Input, Props: map[string]interface{}{"name": "full_name"}},
		{ID: "b", Name: repository.Heading, Props: map[string]interface{}{}, Children: repository.FormBody{
			{ID: "c", Name: repository.Input, Props: map[string]interface{}{"name": "email"}},
		}},
	})
	if len(names) != 2 || names[0] != "full_name" || names[1] != "email" {
		t.Fatalf("field names = %v, want [full_name email]", names)
	}
}

func mustTime(t *testing.T, raw string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
