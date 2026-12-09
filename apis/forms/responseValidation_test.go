package forms

import (
	"bizMate/repository"
	"testing"
)

func toggler(name string, required bool) repository.FormElementType {
	return repository.FormElementType{
		ID:   "el-1",
		Name: repository.TogglerInput,
		Props: map[string]interface{}{
			"name": name, "label": "Toggle", "required": required,
		},
	}
}

func TestValidateFormResponses(t *testing.T) {
	formBody := repository.FormBody{
		toggler("subscribe", true),
		{
			ID:   "el-2",
			Name: repository.SingleSelectInput,
			Props: map[string]interface{}{
				"name": "plan", "label": "Plan", "required": true,
				"options": []interface{}{"free", "pro"},
			},
		},
		{
			ID:   "el-3",
			Name: repository.RadioInput,
			Props: map[string]interface{}{
				"name": "team", "label": "Team",
				// options as {value,label} objects, the shape the designer can save
				"options": []interface{}{map[string]interface{}{"value": "yes", "label": "Yes"}},
			},
		},
		{
			ID:    "el-4",
			Name:  repository.Input,
			Props: map[string]interface{}{"name": "notes", "label": "Notes", "required": false},
		},
		{
			ID:   "el-5",
			Name: repository.FormElementName("selectListInput"), // not in the backend element model
			Props: map[string]interface{}{
				"name": "custom_widget", "label": "Widget", "required": true,
			},
		},
	}

	t.Run("accepts a valid submission", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "custom_widget": "2026-11-30",
		})
		if len(errs) != 0 {
			t.Fatalf("expected no errors, got %v", errs)
		}
	})

	t.Run("rejects unknown fields", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "custom_widget": "x", "hacker": "1",
		})
		if len(errs) != 1 || errs[0] != "unknown field: hacker" {
			t.Fatalf("expected unknown field error, got %v", errs)
		}
	})

	t.Run("enforces required fields", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{})
		if len(errs) != 3 { // subscribe, plan, custom_widget
			t.Fatalf("expected 3 required-field errors, got %v", errs)
		}
	})

	t.Run("rejects an option outside the form definition", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "enterprise", "custom_widget": "x",
		})
		if len(errs) != 1 {
			t.Fatalf("expected option error, got %v", errs)
		}
	})

	t.Run("accepts {value,label} option objects", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "team": "yes", "custom_widget": "x",
		})
		if len(errs) != 0 {
			t.Fatalf("expected no errors, got %v", errs)
		}
	})

	t.Run("rejects wrong value types", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": "true", "plan": "pro", "notes": 42, "custom_widget": "x",
		})
		if len(errs) != 2 {
			t.Fatalf("expected 2 type errors, got %v", errs)
		}
	})

	t.Run("caps string sizes", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "custom_widget": "x",
			"notes": string(make([]byte, maxResponseValueLength+1)),
		})
		if len(errs) != 1 {
			t.Fatalf("expected 1 length error, got %v", errs)
		}
	})

	t.Run("rejects nested and oversized widget values", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro",
			"custom_widget": map[string]interface{}{"nested": []interface{}{"deep"}},
		})
		if len(errs) != 1 {
			t.Fatalf("nested widget value must be rejected, got %v", errs)
		}

		oversizedList := make([]interface{}, maxResponseListLength+1)
		for i := range oversizedList {
			oversizedList[i] = "x"
		}
		errs = validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "custom_widget": oversizedList,
		})
		if len(errs) != 1 {
			t.Fatalf("oversized widget list must be rejected, got %v", errs)
		}

		// flat lists of scalars stay accepted
		errs = validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "custom_widget": []interface{}{"2026-11-30"},
		})
		if len(errs) != 0 {
			t.Fatalf("flat scalar list should pass, got %v", errs)
		}
	})
}

func TestValidateFormResponsesForNewFieldTypes(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "el-1", Name: repository.MultiSelectInput, Props: map[string]interface{}{"name": "skills", "label": "Skills", "options": []interface{}{"go", "ts"}}},
		{ID: "el-2", Name: repository.NumberInput, Props: map[string]interface{}{"name": "age", "label": "Age", "min": float64(18), "max": float64(99)}},
		{ID: "el-3", Name: repository.RatingInput, Props: map[string]interface{}{"name": "nps", "label": "NPS", "max": float64(10)}},
		{ID: "el-4", Name: repository.FileUploadInput, Props: map[string]interface{}{"name": "resume", "label": "Resume"}},
		{ID: "el-5", Name: repository.HiddenInput, Props: map[string]interface{}{"name": "source", "value": "web"}},
	}

	valid := map[string]interface{}{
		"skills": []interface{}{"go", "ts"},
		"age":    float64(30),
		"nps":    float64(9),
		"resume": "65f000000000000000000000",
		"source": "web",
	}
	if errs := validateFormResponses("en", formBody, valid); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}

	for name, tc := range map[string]struct {
		field string
		value interface{}
	}{
		"multi-select must be a list":    {"skills", "go"},
		"multi-select option must exist": {"skills", []interface{}{"rust"}},
		"number must be a number":        {"age", "30"},
		"number below min":               {"age", float64(17)},
		"number above max":               {"age", float64(100)},
		"rating below one":               {"nps", float64(0)},
		"rating above max":               {"nps", float64(11)},
		"rating must be whole":           {"nps", float64(9.5)},
		"file answer must be a string":   {"resume", float64(1)},
		"hidden answer must be a string": {"source", true},
	} {
		t.Run(name, func(t *testing.T) {
			responses := map[string]interface{}{}
			for k, v := range valid {
				responses[k] = v
			}
			responses[tc.field] = tc.value
			if errs := validateFormResponses("en", formBody, responses); len(errs) == 0 {
				t.Fatalf("expected an error for %v", tc.value)
			}
		})
	}
}

func TestValidateFormResponsesWithLogic(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "el-1", Name: repository.RadioInput, Props: map[string]interface{}{
			"name": "kind", "label": "Kind", "options": []interface{}{"personal", "business"},
		}},
		{ID: "el-2", Name: repository.Input, Props: map[string]interface{}{
			"name": "company", "label": "Company", "required": true,
			"showIfField": "kind", "showIfValue": "business",
		}},
		{ID: "el-3", Name: repository.Input, Props: map[string]interface{}{
			"name": "reason", "label": "Reason",
			"requiredIfField": "kind", "requiredIfValue": "business",
		}},
		{ID: "el-4", Name: repository.SingleSelectInput, Props: map[string]interface{}{
			"name": "source", "label": "Source", "allowOther": true,
			"options": []interface{}{"friend"},
		}},
	}

	t.Run("a hidden required field is not required", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal"})
		if len(errs) != 0 {
			t.Fatalf("hidden required field must not fail, got %v", errs)
		}
	})

	t.Run("the conditional required field is required when shown", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "business"})
		if len(errs) != 2 { // company required, reason required-if
			t.Fatalf("expected company and reason to be required, got %v", errs)
		}
	})

	t.Run("stale answers to hidden fields are ignored", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"kind": "personal", "company": 42,
		})
		if len(errs) != 0 {
			t.Fatalf("hidden field value must not be validated, got %v", errs)
		}
	})

	t.Run("the Other option accepts free text", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal", "source": "a podcast"})
		if len(errs) != 0 {
			t.Fatalf("free text for Other must pass, got %v", errs)
		}
	})
}

func TestValidateFormBodyMetaRejectsUnknownLogicField(t *testing.T) {
	body := repository.FormBody{
		{ID: "el-1", Name: repository.Input, Props: map[string]interface{}{"name": "company", "label": "Company", "showIfField": "missing"}},
	}
	if errs := repository.ValidateFormBodyMeta("en", body); len(errs) == 0 {
		t.Fatal("a condition referencing a missing field must be rejected")
	}
}

func TestValidateFormResponsesForConstraints(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "el-1", Name: repository.Input, Props: map[string]interface{}{
			"name": "code", "label": "Code", "minLength": float64(3), "maxLength": float64(5), "pattern": "^[A-Z]+$",
		}},
		{ID: "el-2", Name: repository.MultiSelectInput, Props: map[string]interface{}{
			"name": "tags", "label": "Tags", "options": []interface{}{"a", "b", "c"}, "minSelections": float64(1), "maxSelections": float64(2),
		}},
		{ID: "el-3", Name: repository.DateInput, Props: map[string]interface{}{
			"name": "due", "label": "Due", "minDate": "2026-01-01", "maxDate": "2026-12-31",
		}},
	}

	t.Run("accepts values inside the constraints", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"code": "ABC", "tags": []interface{}{"a"}, "due": "2026-06-15",
		})
		if len(errs) != 0 {
			t.Fatalf("expected no errors, got %v", errs)
		}
	})

	for name, responses := range map[string]map[string]interface{}{
		"too short":           {"code": "AB"},
		"too long":            {"code": "ABCDEF"},
		"pattern mismatch":    {"code": "abc"},
		"too few selections":  {"tags": []interface{}{}},
		"too many selections": {"tags": []interface{}{"a", "b", "c"}},
		"date before min":     {"due": "2025-12-31"},
		"date after max":      {"due": "2027-01-01"},
		"invalid date":        {"due": "not-a-date"},
	} {
		t.Run(name, func(t *testing.T) {
			if errs := validateFormResponses("en", formBody, responses); len(errs) == 0 {
				t.Fatalf("expected an error for %v", responses)
			}
		})
	}
}

func TestValidateFormResponsesSkipsUnvisitedPages(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind", "label": "Kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"jumpIfField": "kind", "jumpIfValue": "business", "jumpToPage": float64(3)}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "personal", "label": "Personal", "required": true}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "company", "label": "Company"}},
	}

	if errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "business"}); len(errs) != 0 {
		t.Fatalf("a skipped page must not require its fields, got %v", errs)
	}
	if errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal"}); len(errs) != 1 {
		t.Fatalf("a visited page must require its fields, got %v", errs)
	}
}

func TestPruneUnreachableResponses(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"jumpIfField": "kind", "jumpIfValue": "business", "jumpToPage": float64(3)}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "personal"}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "company"}},
	}

	responses := map[string]interface{}{"kind": "business", "personal": map[string]interface{}{"junk": "x"}, "company": "Acme"}
	pruneUnreachableResponses(formBody, responses)
	if _, ok := responses["personal"]; ok {
		t.Fatal("answers to a skipped page must be dropped before storing")
	}
	if responses["company"] != "Acme" || responses["kind"] != "business" {
		t.Fatalf("reachable answers must stay: %v", responses)
	}
}

func TestReachableFieldsClampsOutOfRangeJump(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"jumpIfField": "kind", "jumpIfValue": "x", "jumpToPage": float64(99)}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "middle"}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "last"}},
	}
	reachable := reachableFieldNames(formBody, map[string]interface{}{"kind": "x"})
	if reachable == nil || !reachable["last"] {
		t.Fatalf("an out-of-range jump must land on the last page, got %v", reachable)
	}
}

func TestPruneKeepsAnswersOnThePageTheBrowserShows(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"jumpIfField": "kind", "jumpIfValue": "x", "jumpToPage": float64(3)}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "personal"}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "company", "showIfField": "kind", "showIfValue": "never"}},
	}

	responses := map[string]interface{}{"kind": "x", "personal": "keep me"}
	pruneUnreachableResponses(formBody, responses)
	if responses["personal"] != "keep me" {
		t.Fatal("an answer on the page the browser actually shows must not be pruned")
	}
}
