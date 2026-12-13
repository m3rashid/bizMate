package forms

import (
	"bizMate/repository"
	"encoding/json"
	"os"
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

func condition(field, operator string, value interface{}) map[string]interface{} {
	return map[string]interface{}{"field": field, "operator": operator, "value": value}
}

func conditionList(conditions []map[string]interface{}) []interface{} {
	items := make([]interface{}, len(conditions))
	for index, item := range conditions {
		items[index] = item
	}
	return items
}

// anyOf matches when any of the conditions does: the root joins one all-group per condition.
func anyOf(conditions ...map[string]interface{}) map[string]interface{} {
	groups := []interface{}{}
	for _, item := range conditions {
		groups = append(groups, map[string]interface{}{"match": "all", "conditions": []interface{}{item}})
	}
	return map[string]interface{}{"match": "any", "groups": groups}
}

func allOf(conditions ...map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"match":  "all",
		"groups": []interface{}{map[string]interface{}{"match": "all", "conditions": conditionList(conditions)}},
	}
}

func TestValidateFormResponsesWithLogic(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "el-1", Name: repository.RadioInput, Props: map[string]interface{}{
			"name": "kind", "label": "Kind", "options": []interface{}{"personal", "business"},
		}},
		{ID: "el-2", Name: repository.Input, Props: map[string]interface{}{
			"name": "company", "label": "Company", "required": true,
			"logic": map[string]interface{}{"show": allOf(condition("kind", "equals", "business"))},
		}},
		{ID: "el-3", Name: repository.Input, Props: map[string]interface{}{
			"name": "reason", "label": "Reason",
			"logic": map[string]interface{}{"require": allOf(condition("kind", "equals", "business"))},
		}},
		{ID: "el-4", Name: repository.SingleSelectInput, Props: map[string]interface{}{
			"name": "source", "label": "Source", "allowOther": true,
			"options": []interface{}{"friend"},
		}},
		{ID: "el-5", Name: repository.NumberInput, Props: map[string]interface{}{
			"name": "amount", "label": "Amount",
		}},
		{ID: "el-6", Name: repository.Input, Props: map[string]interface{}{
			"name": "approval", "label": "Approval",
			"logic": map[string]interface{}{"require": allOf(condition("amount", "gt", float64(1000)))},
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

	t.Run("a number comparison makes a field required", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal", "amount": float64(1500)})
		if len(errs) != 1 {
			t.Fatalf("approval must be required over the threshold, got %v", errs)
		}
		errs = validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal", "amount": float64(500)})
		if len(errs) != 0 {
			t.Fatalf("approval must not be required under the threshold, got %v", errs)
		}
	})

	t.Run("a hidden answer is kept but still validated", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal", "company": 42})
		if len(errs) != 1 {
			t.Fatalf("a malformed hidden answer must be rejected, got %v", errs)
		}
		errs = validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal", "company": "Acme"})
		if len(errs) != 0 {
			t.Fatalf("a valid hidden answer must pass, got %v", errs)
		}
	})

	t.Run("any group matches owner or admin", func(t *testing.T) {
		body := repository.FormBody{
			{ID: "role", Name: repository.Input, Props: map[string]interface{}{"name": "role"}},
			{ID: "secret", Name: repository.Input, Props: map[string]interface{}{
				"name": "secret", "required": true,
				"logic": map[string]interface{}{"show": anyOf(condition("role", "equals", "owner"), condition("role", "equals", "admin"))},
			}},
		}
		if errs := validateFormResponses("en", body, map[string]interface{}{"role": "owner"}); len(errs) != 1 {
			t.Fatalf("owner must see the field, got %v", errs)
		}
		if errs := validateFormResponses("en", body, map[string]interface{}{"role": "admin"}); len(errs) != 1 {
			t.Fatalf("admin must see the field, got %v", errs)
		}
		if errs := validateFormResponses("en", body, map[string]interface{}{"role": "member"}); len(errs) != 0 {
			t.Fatalf("member must not see the field, got %v", errs)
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
		{ID: "el-1", Name: repository.Input, Props: map[string]interface{}{
			"name": "company", "label": "Company",
			"logic": map[string]interface{}{"show": allOf(condition("missing", "equals", "x"))},
		}},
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
	jump := func(condition map[string]interface{}, target interface{}) map[string]interface{} {
		return map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": condition, "target": target}},
		}}
	}
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind", "label": "Kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: jump(allOf(condition("kind", "equals", "business")), float64(3))},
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

func TestPageCanEndTheFormEarly(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": allOf(condition("kind", "equals", "personal")), "target": "end"}},
		}}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "company", "required": true}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "extra"}},
	}

	if errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "personal"}); len(errs) != 0 {
		t.Fatalf("pages after an early end must not require their fields, got %v", errs)
	}
	if errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "business"}); len(errs) != 1 {
		t.Fatalf("pages before the end must still be validated, got %v", errs)
	}
}

func TestBackwardJumpStopsOnARevisitedPage(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "middle"}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": map[string]interface{}{}, "target": float64(1)}},
		}}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "last"}},
	}

	reachable := reachableFieldNames(formBody, map[string]interface{}{})
	if reachable == nil || !reachable["middle"] || reachable["last"] {
		t.Fatalf("the walk must stop when a backward jump revisits a page, got %v", reachable)
	}
}

func TestPruneUnreachableResponses(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": allOf(condition("kind", "equals", "business")), "target": float64(3)}},
		}}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "personal"}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "company"}},
	}

	responses := map[string]interface{}{"kind": "business", "personal": "junk", "company": "Acme"}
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
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": allOf(condition("kind", "equals", "x")), "target": float64(99)}},
		}}},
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
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": allOf(condition("kind", "equals", "x")), "target": float64(3)}},
		}}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "personal"}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "company", "logic": map[string]interface{}{
			"show": allOf(condition("kind", "equals", "never")),
		}}},
	}

	responses := map[string]interface{}{"kind": "x", "personal": "keep me"}
	pruneUnreachableResponses(formBody, responses)
	if responses["personal"] != "keep me" {
		t.Fatal("an answer on the page the browser actually shows must not be pruned")
	}
}

func TestHiddenPageIsSkipped(t *testing.T) {
	formBody := repository.FormBody{
		{ID: "p1", Name: repository.Input, Props: map[string]interface{}{"name": "kind"}},
		{ID: "b1", Name: repository.PageBreak, Props: map[string]interface{}{}},
		{ID: "p2", Name: repository.Input, Props: map[string]interface{}{"name": "hiddenPage", "required": true}},
		{ID: "b2", Name: repository.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"show": allOf(condition("kind", "equals", "show-me")),
		}}},
		{ID: "p3", Name: repository.Input, Props: map[string]interface{}{"name": "last"}},
	}

	if errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "skip"}); len(errs) != 0 {
		t.Fatalf("a hidden page must not require its fields, got %v", errs)
	}
	if errs := validateFormResponses("en", formBody, map[string]interface{}{"kind": "show-me"}); len(errs) != 1 {
		t.Fatalf("a shown page must require its fields, got %v", errs)
	}
}

// TestLogicFixtures runs the same cases as the web test: the fixture file is
// the contract between the server evaluator and the browser preview.
func TestLogicFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/components/apps/forms/designer/logicFixtures.json")
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	var fixtures struct {
		Visibility []struct {
			Name    string                 `json:"name"`
			Body    repository.FormBody    `json:"body"`
			Answers map[string]interface{} `json:"answers"`
			Field   string                 `json:"field"`
			Expect  bool                   `json:"expect"`
		} `json:"visibility"`
		Required []struct {
			Name    string                 `json:"name"`
			Body    repository.FormBody    `json:"body"`
			Answers map[string]interface{} `json:"answers"`
			Field   string                 `json:"field"`
			Expect  bool                   `json:"expect"`
		} `json:"required"`
		Pages []struct {
			Name    string                 `json:"name"`
			Body    repository.FormBody    `json:"body"`
			Answers map[string]interface{} `json:"answers"`
			From    int                    `json:"from"`
			Expect  int                    `json:"expect"`
		} `json:"pages"`
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("parse fixtures: %v", err)
	}

	elementByName := func(body repository.FormBody, name string) repository.FormElementType {
		elements := map[string]repository.FormElementType{}
		collectFormElements(body, elements)
		return elements[name]
	}

	for _, testCase := range fixtures.Visibility {
		t.Run("visible: "+testCase.Name, func(t *testing.T) {
			if got := elementIsVisible(elementByName(testCase.Body, testCase.Field), testCase.Answers); got != testCase.Expect {
				t.Fatalf("elementIsVisible() = %v, want %v", got, testCase.Expect)
			}
		})
	}

	for _, testCase := range fixtures.Required {
		t.Run("required: "+testCase.Name, func(t *testing.T) {
			if got := elementIsRequired(elementByName(testCase.Body, testCase.Field), testCase.Answers); got != testCase.Expect {
				t.Fatalf("elementIsRequired() = %v, want %v", got, testCase.Expect)
			}
		})
	}

	for _, testCase := range fixtures.Pages {
		t.Run("page: "+testCase.Name, func(t *testing.T) {
			if got := nextPageIndex(formPages(testCase.Body), testCase.From, testCase.Answers); got != testCase.Expect {
				t.Fatalf("nextPageIndex() = %v, want %v", got, testCase.Expect)
			}
		})
	}
}
