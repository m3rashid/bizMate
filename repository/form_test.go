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
