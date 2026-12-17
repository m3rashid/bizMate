package workflow

import (
	"encoding/json"
	"os"
	"testing"

	"bizMate/internal/domain/model"
)

// The fixture is shared with the browser test (logic.conformance.test.ts):
// one JSON file pins both implementations of the form-condition logic.
type formLogicConditionSetCase struct {
	Name            string                     `json:"name"`
	Set             model.WorkflowConditionSet `json:"set"`
	Payload         map[string]interface{}     `json:"payload"`
	Expected        bool                       `json:"expected"`
	KnownDivergence bool                       `json:"knownDivergence"`
	GoExpected      *bool                      `json:"goExpected"`
	TSExpected      *bool                      `json:"tsExpected"`
	Reason          string                     `json:"reason"`
}

type formLogicVisibilityCase struct {
	Name            string                 `json:"name"`
	Element         model.FormElementType  `json:"element"`
	Responses       map[string]interface{} `json:"responses"`
	ExpectedVisible bool                   `json:"expectedVisible"`
	KnownDivergence bool                   `json:"knownDivergence"`
	GoExpected      *bool                  `json:"goExpected"`
	TSExpected      *bool                  `json:"tsExpected"`
	Reason          string                 `json:"reason"`
}

type formLogicFixture struct {
	ConditionSetCases []formLogicConditionSetCase `json:"conditionSetCases"`
	VisibilityCases   []formLogicVisibilityCase   `json:"visibilityCases"`
}

func loadFormLogicFixture(t *testing.T) formLogicFixture {
	t.Helper()
	raw, err := os.ReadFile("../../../testdata/formLogicCases.json")
	if err != nil {
		t.Fatalf("read form logic fixture: %v", err)
	}
	fixture := formLogicFixture{}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("parse form logic fixture: %v", err)
	}
	return fixture
}

// wantBool picks the documented per-side value of a known divergence, so the
// fixture keeps pinning both implementations instead of dropping the case.
func wantBool(t *testing.T, name string, expected bool, knownDivergence bool, goExpected *bool, reason string) bool {
	t.Helper()
	if !knownDivergence {
		return expected
	}
	if goExpected == nil {
		t.Fatalf("case %q is a known divergence without goExpected (reason: %s)", name, reason)
	}
	return *goExpected
}

func TestFormLogicConditionSetConformance(t *testing.T) {
	fixture := loadFormLogicFixture(t)
	if len(fixture.ConditionSetCases) == 0 {
		t.Fatal("the shared fixture has no conditionSetCases")
	}

	for _, testCase := range fixture.ConditionSetCases {
		t.Run(testCase.Name, func(t *testing.T) {
			got := EvaluateConditions(testCase.Set, testCase.Payload)
			want := wantBool(t, testCase.Name, testCase.Expected, testCase.KnownDivergence, testCase.GoExpected, testCase.Reason)
			if got != want {
				t.Fatalf("EvaluateConditions() = %v, want %v (known divergence: %v, reason: %s)", got, want, testCase.KnownDivergence, testCase.Reason)
			}
			if testCase.KnownDivergence && testCase.TSExpected != nil && *testCase.TSExpected == got {
				t.Fatalf("case %q is marked as a divergence but Go and TS now agree on %v; remove knownDivergence", testCase.Name, got)
			}
		})
	}
}

// TestFormLogicVisibilityConformance is the workflow-package half of the
// visibility cases; internal/services/forms additionally checks them through
// ElementIsVisible, the real oracle.
func TestFormLogicVisibilityConformance(t *testing.T) {
	fixture := loadFormLogicFixture(t)
	if len(fixture.VisibilityCases) == 0 {
		t.Fatal("the shared fixture has no visibilityCases")
	}

	for _, testCase := range fixture.VisibilityCases {
		t.Run(testCase.Name, func(t *testing.T) {
			show := model.ParseFormLogic(testCase.Element).Show
			got := show == nil || EvaluateConditions(*show, testCase.Responses)
			want := wantBool(t, testCase.Name, testCase.ExpectedVisible, testCase.KnownDivergence, testCase.GoExpected, testCase.Reason)
			if got != want {
				t.Fatalf("show-set evaluation = %v, want %v (known divergence: %v, reason: %s)", got, want, testCase.KnownDivergence, testCase.Reason)
			}
		})
	}
}
