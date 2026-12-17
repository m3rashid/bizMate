package forms

import (
	"bizMate/internal/data/repository"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestAnalyticsIncludesNestedFieldsAndIgnoresMalformedOptions(t *testing.T) {
	form := repository.Form{
		FormBody: repository.FormBody{{
			Name: repository.FormElementName("layout"),
			Children: []repository.FormElementType{
				{
					Name:  repository.TogglerInput,
					Props: map[string]interface{}{"name": "nested_toggle", "label": "Nested toggle"},
				},
				{
					Name: repository.RadioInput,
					Props: map[string]interface{}{
						"name": "nested_choice", "label": "Nested choice",
						"options": []interface{}{map[string]interface{}{"value": "yes", "label": "Yes"}},
					},
				},
				{
					Name:  repository.SingleSelectInput,
					Props: map[string]interface{}{"name": "broken", "label": "Broken"},
				},
			},
		}},
	}

	analysis := newFormAnalysis(&form)
	addFormResponseToAnalysis(analysis, repository.FormResponseView{
		Response: map[string]interface{}{"nested_toggle": true, "nested_choice": "yes"},
	})
	if len(analysis) != 3 {
		t.Fatalf("expected all nested fields, got %d", len(analysis))
	}
	if analysis[0].Counts["True"] != 1 || analysis[1].Counts["yes"] != 1 {
		t.Fatalf("nested answers were not counted: %#v", analysis)
	}
	if len(analysis[2].Counts) != 0 {
		t.Fatalf("malformed legacy options should be safely ignored: %#v", analysis[2].Counts)
	}
}

func TestAnalyticsCountsEveryFieldTypeAndSummarizes(t *testing.T) {
	form := repository.Form{FormBody: repository.FormBody{
		{Name: repository.MultiSelectInput, Props: map[string]interface{}{"name": "skills", "label": "Skills", "options": []interface{}{"go", "ts"}}},
		{Name: repository.RatingInput, Props: map[string]interface{}{"name": "rating", "label": "Rating", "max": float64(5)}},
		{Name: repository.NumberInput, Props: map[string]interface{}{"name": "age", "label": "Age"}},
		{Name: repository.Input, Props: map[string]interface{}{"name": "email", "label": "Email"}},
		{Name: repository.FileUploadInput, Props: map[string]interface{}{"name": "resume", "label": "Resume"}},
		{Name: repository.DateInput, Props: map[string]interface{}{"name": "due", "label": "Due"}},
	}}

	analysis := newFormAnalysis(&form)
	if len(analysis) != 6 {
		t.Fatalf("expected every field type to be analyzed, got %d", len(analysis))
	}

	response := repository.FormResponseView{Response: map[string]interface{}{
		"skills": []interface{}{"go", "ts"}, "rating": float64(4), "age": float64(30),
		"email": "a@b.c", "resume": "file-id", "due": "2026-06-15",
	}}
	addFormResponseToAnalysis(analysis, response)

	for _, check := range []struct {
		name  string
		key   string
		count int
	}{
		{"skills", "go", 1},
		{"skills", "ts", 1},
		{"rating", "4", 1},
		{"age", "30", 1},
		{"email", "Answered", 1},
		{"resume", "Uploaded", 1},
		{"due", "2026-06-15", 1},
	} {
		if analysis[indexOfField(analysis, check.name)].Counts[check.key] != check.count {
			t.Fatalf("%s/%s was not counted: %#v", check.name, check.key, analysis[indexOfField(analysis, check.name)].Counts)
		}
	}

	counters := newAnalysisCounters()
	counters.add(response, analysis)
	counters.add(repository.FormResponseView{}, analysis)
	summary := counters.summary(4, map[string]int{"direct": 4}, map[string]int{"desktop": 4}, analysis)

	if summary.Responses != 2 || summary.Views != 4 || summary.CompletionRate == nil || *summary.CompletionRate != 50 {
		t.Fatalf("summary counts = %#v", summary)
	}
	if noViews := completionRate(2, 0); noViews != nil {
		t.Fatalf("completion rate without views should be nil, got %v", *noViews)
	}
	if capped := completionRate(17, 1); capped == nil || *capped != 100 {
		t.Fatalf("completion rate should cap at 100, got %v", capped)
	}
	if len(summary.DropOff) != 6 || summary.DropOff[0].Answered != 1 || summary.DropOff[0].Dropped != 1 {
		t.Fatalf("drop-off = %#v", summary.DropOff)
	}
}

func indexOfField(fields []Analysis, name string) int {
	for i := range fields {
		if fields[i].Name == name {
			return i
		}
	}
	return -1
}

func TestResponseFieldAnsweredHandlesMongoArrays(t *testing.T) {
	if responseFieldAnswered(primitive.A{}) {
		t.Fatal("an empty selection is not an answer")
	}
	if !responseFieldAnswered(primitive.A{"go"}) {
		t.Fatal("a non-empty selection is an answer")
	}
	if responseFieldAnswered("") || !responseFieldAnswered("text") {
		t.Fatal("string answers")
	}
	if responseFieldAnswered(nil) || !responseFieldAnswered(float64(0)) {
		t.Fatal("scalar answers")
	}
}
