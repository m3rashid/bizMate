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
			Name: repository.FormElementName("dateInput"), // not in the backend element model
			Props: map[string]interface{}{
				"name": "meeting_date", "label": "Date", "required": true,
			},
		},
	}

	t.Run("accepts a valid submission", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "meeting_date": "2026-11-30",
		})
		if len(errs) != 0 {
			t.Fatalf("expected no errors, got %v", errs)
		}
	})

	t.Run("rejects unknown fields", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "meeting_date": "x", "hacker": "1",
		})
		if len(errs) != 1 || errs[0] != "unknown field: hacker" {
			t.Fatalf("expected unknown field error, got %v", errs)
		}
	})

	t.Run("enforces required fields", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{})
		if len(errs) != 3 { // subscribe, plan, meeting_date
			t.Fatalf("expected 3 required-field errors, got %v", errs)
		}
	})

	t.Run("rejects an option outside the form definition", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "enterprise", "meeting_date": "x",
		})
		if len(errs) != 1 {
			t.Fatalf("expected option error, got %v", errs)
		}
	})

	t.Run("accepts {value,label} option objects", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "team": "yes", "meeting_date": "x",
		})
		if len(errs) != 0 {
			t.Fatalf("expected no errors, got %v", errs)
		}
	})

	t.Run("rejects wrong value types", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": "true", "plan": "pro", "notes": 42, "meeting_date": "x",
		})
		if len(errs) != 2 {
			t.Fatalf("expected 2 type errors, got %v", errs)
		}
	})

	t.Run("caps string sizes", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "meeting_date": "x",
			"notes": string(make([]byte, maxResponseValueLength+1)),
		})
		if len(errs) != 1 {
			t.Fatalf("expected 1 length error, got %v", errs)
		}
	})

	t.Run("rejects nested and oversized widget values", func(t *testing.T) {
		errs := validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro",
			"meeting_date": map[string]interface{}{"nested": []interface{}{"deep"}},
		})
		if len(errs) != 1 {
			t.Fatalf("nested widget value must be rejected, got %v", errs)
		}

		oversizedList := make([]interface{}, maxResponseListLength+1)
		for i := range oversizedList {
			oversizedList[i] = "x"
		}
		errs = validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "meeting_date": oversizedList,
		})
		if len(errs) != 1 {
			t.Fatalf("oversized widget list must be rejected, got %v", errs)
		}

		// flat lists of scalars stay accepted
		errs = validateFormResponses("en", formBody, map[string]interface{}{
			"subscribe": true, "plan": "pro", "meeting_date": []interface{}{"2026-11-30"},
		})
		if len(errs) != 0 {
			t.Fatalf("flat scalar list should pass, got %v", errs)
		}
	})
}
