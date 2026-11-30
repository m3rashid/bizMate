package forms

import (
	"bizMate/repository"
	"testing"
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
	addFormResponseToAnalysis(analysis, repository.FormResponse{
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
