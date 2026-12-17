package forms

import (
	"testing"

	"bizMate/internal/domain/model"
)

func TestSelectFormElementsRequireValidOptions(t *testing.T) {
	base := model.FormElementType{
		ID:   "field",
		Name: model.SingleSelectInput,
		Props: map[string]interface{}{
			"name": "choice", "label": "Choice",
		},
	}
	if errs := validateFormElementInstance(base); len(errs) == 0 {
		t.Fatal("missing options should be rejected")
	}

	base.Props["options"] = []interface{}{42}
	if errs := validateFormElementInstance(base); len(errs) == 0 {
		t.Fatal("malformed options should be rejected")
	}

	base.Props["options"] = []interface{}{"one", map[string]interface{}{"value": "two", "label": "Two"}}
	if errs := validateFormElementInstance(base); len(errs) != 0 {
		t.Fatalf("valid options should pass, got %v", errs)
	}
}

func TestPageJumpMustTargetAnExistingPage(t *testing.T) {
	body := model.FormBody{
		{ID: "a", Name: model.Input, Props: map[string]interface{}{"name": "a"}},
		{ID: "b", Name: model.PageBreak, Props: map[string]interface{}{"logic": map[string]interface{}{
			"jumps": []interface{}{map[string]interface{}{"condition": map[string]interface{}{}, "target": float64(3)}},
		}}},
		{ID: "c", Name: model.Input, Props: map[string]interface{}{"name": "c"}},
	}
	if errs := ValidateFormBodyMeta(body); len(errs) == 0 {
		t.Fatal("a jump past the last page must be rejected")
	}

	body[1].Props["logic"] = map[string]interface{}{
		"jumps": []interface{}{map[string]interface{}{"condition": map[string]interface{}{}, "target": float64(2)}},
	}
	if errs := ValidateFormBodyMeta(body); len(errs) != 0 {
		t.Fatalf("a jump to the second page must pass, got %v", errs)
	}

	body[1].Props["logic"] = map[string]interface{}{
		"jumps": []interface{}{map[string]interface{}{"condition": map[string]interface{}{}, "target": "end"}},
	}
	if errs := ValidateFormBodyMeta(body); len(errs) != 0 {
		t.Fatalf("ending the form must pass, got %v", errs)
	}
}

func TestLogicConditionsMustReferenceExistingFields(t *testing.T) {
	body := model.FormBody{
		{ID: "a", Name: model.Input, Props: map[string]interface{}{"name": "a"}},
		{ID: "b", Name: model.Input, Props: map[string]interface{}{"name": "b", "logic": map[string]interface{}{
			"show": map[string]interface{}{
				"match": "any",
				"groups": []interface{}{map[string]interface{}{
					"match":      "all",
					"conditions": []interface{}{map[string]interface{}{"field": "missing", "operator": "equals", "value": "x"}},
				}},
			},
		}}},
	}
	if errs := ValidateFormBodyMeta(body); len(errs) == 0 {
		t.Fatal("a condition on a missing field must be rejected")
	}

	body[1].Props["logic"] = map[string]interface{}{
		"show": map[string]interface{}{
			"match": "any",
			"groups": []interface{}{map[string]interface{}{
				"match":      "all",
				"conditions": []interface{}{map[string]interface{}{"field": "a", "operator": "equals", "value": "x"}},
			}},
		},
	}
	if errs := ValidateFormBodyMeta(body); len(errs) != 0 {
		t.Fatalf("a condition on an existing field must pass, got %v", errs)
	}

	body[1].Props["logic"].(map[string]interface{})["show"] = map[string]interface{}{
		"match": "any",
		"groups": []interface{}{map[string]interface{}{
			"match":      "all",
			"conditions": []interface{}{map[string]interface{}{"field": "a", "operator": "bogus"}},
		}},
	}
	if errs := ValidateFormBodyMeta(body); len(errs) == 0 {
		t.Fatal("an unknown operator must be rejected")
	}
}
