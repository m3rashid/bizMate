package agents

import (
	"testing"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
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
}
