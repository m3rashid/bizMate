package agents

import (
	"testing"

	"bizMate/contracts"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestAgentAccountUsageFromModelClampsRemaining(t *testing.T) {
	if got := contracts.AgentAccountUsageFromModel(repository.CreditAccount{Limit: 10, Reserved: 3, Used: 4}); got.Remaining != 3 {
		t.Fatalf("remaining = %v, want 3", got.Remaining)
	}
	if got := contracts.AgentAccountUsageFromModel(repository.CreditAccount{Limit: 10, Reserved: 8, Used: 5}); got.Remaining != 0 {
		t.Fatalf("overdrawn remaining = %v, want 0", got.Remaining)
	}
}

func TestNormalizeApprovalPolicy(t *testing.T) {
	if got, err := normalizeApprovalPolicy(""); err != nil || got != "read_only" {
		t.Fatalf("empty policy = %q, %v; want read_only, nil", got, err)
	}
	if got, err := normalizeApprovalPolicy("ask"); err != nil || got != "ask" {
		t.Fatalf("ask policy = %q, %v; want ask, nil", got, err)
	}
	if _, err := normalizeApprovalPolicy("everything"); err == nil {
		t.Fatal("unknown policy must be rejected")
	}
}

func TestRequestedPermissions(t *testing.T) {
	userId := uuid.New()
	scopes := []contracts.AgentScopeInput{
		{ObjectType: string(repository.FormObjectType), Level: int32(repository.PermissionLevelCreate | repository.PermissionLevelUpdate)},
		{ObjectType: string(repository.TaskObjectType), Level: int32(repository.PermissionLevelRead)},
	}

	got, err := requestedPermissions(scopes, userId)
	if err != nil {
		t.Fatalf("requestedPermissions() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d permissions, want 2", len(got))
	}
	if got[0].ObjectID != uuid.Nil || got[0].UserID != userId {
		t.Fatal("scope must be a workspace-wide grant owned by the user")
	}

	if _, err := requestedPermissions([]contracts.AgentScopeInput{{ObjectType: "form", Level: 1}, {ObjectType: "form", Level: 2}}, userId); err == nil {
		t.Fatal("duplicate object type must be rejected")
	}
	if _, err := requestedPermissions([]contracts.AgentScopeInput{{ObjectType: "form", Level: 0}}, userId); err == nil {
		t.Fatal("zero level must be rejected")
	}
	if _, err := requestedPermissions([]contracts.AgentScopeInput{{ObjectType: "form", Level: 128}}, userId); err == nil {
		t.Fatal("level outside the mask must be rejected")
	}
	if _, err := requestedPermissions([]contracts.AgentScopeInput{{ObjectType: " ", Level: 2}}, userId); err == nil {
		t.Fatal("blank object type must be rejected")
	}
}

func TestValidStatusTransition(t *testing.T) {
	allowed := [][2]string{{"active", "paused"}, {"paused", "active"}, {"active", "archived"}, {"paused", "archived"}}
	for _, pair := range allowed {
		if !validStatusTransition(pair[0], pair[1]) {
			t.Fatalf("%s -> %s should be allowed", pair[0], pair[1])
		}
	}

	denied := [][2]string{{"archived", "active"}, {"archived", "paused"}, {"active", "active"}, {"paused", "paused"}, {"active", "nonsense"}}
	for _, pair := range denied {
		if validStatusTransition(pair[0], pair[1]) {
			t.Fatalf("%s -> %s should be denied", pair[0], pair[1])
		}
	}
}

func TestAgentStatusEventCode(t *testing.T) {
	cases := map[string]string{
		"paused":   repository.AgentEventPaused,
		"archived": repository.AgentEventArchived,
		"active":   repository.AgentEventResumed,
	}
	for status, want := range cases {
		if got := agentStatusEventCode(status); got != want {
			t.Fatalf("agentStatusEventCode(%q) = %q, want %q", status, got, want)
		}
	}
}

func TestKnownObjectTypesIncludesCoreTypes(t *testing.T) {
	for _, objectType := range []repository.ObjectType{
		repository.FormObjectType,
		repository.TaskObjectType,
		repository.WorkspaceObjectType,
		repository.AgentObjectType,
	} {
		if !knownObjectTypes[string(objectType)] {
			t.Fatalf("%s missing from knownObjectTypes", objectType)
		}
	}
	if knownObjectTypes["payment"] {
		t.Fatal("unexpected object type")
	}
}

func TestNumericFromFloat(t *testing.T) {
	for _, value := range []float64{0, 12.5, 1000} {
		numeric, err := numericFromFloat(value)
		if err != nil || !numeric.Valid {
			t.Fatalf("numericFromFloat(%v) = %+v, err = %v", value, numeric, err)
		}
		got, err := numeric.Float64Value()
		if err != nil || got.Float64 != value {
			t.Fatalf("round trip = %+v, err = %v, want %v", got, err, value)
		}
	}
}
