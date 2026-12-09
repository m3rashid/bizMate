package forms

import (
	"bizMate/repository"
	"testing"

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
	req := CreateFormWithBodyReqBody{
		CreateFormReqBody: CreateFormReqBody{Title: "A valid title", SubmitText: "Submit", CancelText: "Cancel"},
	}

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
