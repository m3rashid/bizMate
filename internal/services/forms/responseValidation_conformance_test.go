package forms

import (
	"encoding/json"
	"os"
	"testing"

	"bizMate/internal/domain/model"
)

// The fixture is shared with the browser test (logic.conformance.test.ts):
// one JSON file pins ElementIsVisible and the designer's isElementVisible.
type formVisibilityConformanceCase struct {
	Name            string                 `json:"name"`
	Element         model.FormElementType  `json:"element"`
	Responses       map[string]interface{} `json:"responses"`
	ExpectedVisible bool                   `json:"expectedVisible"`
	KnownDivergence bool                   `json:"knownDivergence"`
	GoExpected      *bool                  `json:"goExpected"`
	TSExpected      *bool                  `json:"tsExpected"`
	Reason          string                 `json:"reason"`
}

func TestElementIsVisibleConformance(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/formLogicCases.json")
	if err != nil {
		t.Fatalf("read form logic fixture: %v", err)
	}
	var fixture struct {
		VisibilityCases []formVisibilityConformanceCase `json:"visibilityCases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("parse form logic fixture: %v", err)
	}
	if len(fixture.VisibilityCases) == 0 {
		t.Fatal("the shared fixture has no visibilityCases")
	}

	for _, testCase := range fixture.VisibilityCases {
		t.Run(testCase.Name, func(t *testing.T) {
			got := ElementIsVisible(testCase.Element, testCase.Responses)
			want := testCase.ExpectedVisible
			if testCase.KnownDivergence {
				if testCase.GoExpected == nil {
					t.Fatalf("case %q is a known divergence without goExpected (reason: %s)", testCase.Name, testCase.Reason)
				}
				want = *testCase.GoExpected
			}
			if got != want {
				t.Fatalf("ElementIsVisible() = %v, want %v (known divergence: %v, reason: %s)", got, want, testCase.KnownDivergence, testCase.Reason)
			}
		})
	}
}
