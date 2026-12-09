package repository

import "testing"

func TestSelectFormElementsRequireValidOptions(t *testing.T) {
	base := FormElementType{
		ID:   "field",
		Name: SingleSelectInput,
		Props: map[string]interface{}{
			"name": "choice", "label": "Choice",
		},
	}
	if errs := base.validateFormElementInstance("en"); len(errs) == 0 {
		t.Fatal("missing options should be rejected")
	}

	base.Props["options"] = []interface{}{42}
	if errs := base.validateFormElementInstance("en"); len(errs) == 0 {
		t.Fatal("malformed options should be rejected")
	}

	base.Props["options"] = []interface{}{"one", map[string]interface{}{"value": "two", "label": "Two"}}
	if errs := base.validateFormElementInstance("en"); len(errs) != 0 {
		t.Fatalf("valid options should pass, got %v", errs)
	}
}

func TestPageJumpMustTargetAnExistingPage(t *testing.T) {
	body := FormBody{
		{ID: "a", Name: Input, Props: map[string]interface{}{"name": "a"}},
		{ID: "b", Name: PageBreak, Props: map[string]interface{}{"jumpToPage": float64(3)}},
		{ID: "c", Name: Input, Props: map[string]interface{}{"name": "c"}},
	}
	if errs := ValidateFormBodyMeta("en", body); len(errs) == 0 {
		t.Fatal("a jump past the last page must be rejected")
	}

	body[1].Props["jumpToPage"] = float64(2)
	if errs := ValidateFormBodyMeta("en", body); len(errs) != 0 {
		t.Fatalf("a jump to the second page must pass, got %v", errs)
	}
}
