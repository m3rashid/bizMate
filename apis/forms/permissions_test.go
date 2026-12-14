package forms

import (
	"fmt"
	"net/http"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"
)

// A role with analytics access but no access to individual responses may read
// the analysis and nothing else: both the page and the API check the same
// permission (MD-76).
func TestAnalyticsChecksItsOwnPermission(t *testing.T) {
	env := harness.Require(t)
	formID := createFormForTest(t, env)

	analyst := env.AddMember(t, "Analyst")
	env.Grant(t, analyst, repository.FormAnalysisObjectType, repository.PermissionLevelRead)

	analysis := env.DoAs(t, analyst, http.MethodGet, fmt.Sprintf("/api/%s/forms/analysis/%s", env.Workspace.ID, formID), nil)
	if analysis.Status != http.StatusOK {
		t.Fatalf("analytics with form_analysis read = %d, want 200 (%s)", analysis.Status, analysis.Raw)
	}

	// 403 since MD-223: authenticated, but the permission middleware denies
	count := env.DoAs(t, analyst, http.MethodGet, fmt.Sprintf("/api/%s/forms/response/%s/count", env.Workspace.ID, formID), nil)
	if count.Status != http.StatusForbidden {
		t.Fatalf("responses with only form_analysis read = %d, want 403", count.Status)
	}

	// the same permission is not a license to read the form itself either
	all := env.DoAs(t, analyst, http.MethodGet, fmt.Sprintf("/api/%s/forms/all", env.Workspace.ID), nil)
	if all.Status != http.StatusForbidden {
		t.Fatalf("form list with only form_analysis read = %d, want 403", all.Status)
	}
}
