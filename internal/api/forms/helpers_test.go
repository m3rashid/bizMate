package forms

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/domain/model"
	"testing"

	"github.com/go-playground/validator/v10"
)

func TestCreateFormRequiresAtLeastOneElement(t *testing.T) {
	validate := validator.New()
	req := contracts.CreateFormWithBodyReqBody{Title: "A valid title", SubmitText: "Submit", CancelText: "Cancel"}

	if err := validate.Struct(req); err == nil {
		t.Fatal("a form without elements must be rejected at creation")
	}

	req.FormBody = model.FormBody{
		{ID: "el-1", Name: model.Input, Props: map[string]interface{}{"name": "name", "label": "Name"}},
	}
	if err := validate.Struct(req); err != nil {
		t.Fatalf("a form with one element must be accepted, got %v", err)
	}
}

func TestFormFieldNamesWalksNestedElements(t *testing.T) {
	names := formFieldNames(model.FormBody{
		{ID: "a", Name: model.Input, Props: map[string]interface{}{"name": "full_name"}},
		{ID: "b", Name: model.Heading, Props: map[string]interface{}{}, Children: model.FormBody{
			{ID: "c", Name: model.Input, Props: map[string]interface{}{"name": "email"}},
		}},
	})
	if len(names) != 2 || names[0] != "full_name" || names[1] != "email" {
		t.Fatalf("field names = %v, want [full_name email]", names)
	}
}
