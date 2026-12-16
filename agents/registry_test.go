package agents

import (
	"context"
	"encoding/json"
	"testing"

	"bizMate/repository"
)

func noopHandler(context.Context, ToolEnv, json.RawMessage) (ToolResult, error) {
	return ToolResult{}, nil
}

func testTool(name string, tier MCPTier) Tool {
	return Tool{Name: name, InputSchema: json.RawMessage(`{"type":"object"}`), MCPTier: tier, Handler: noopHandler}
}

// The registry may only read agent and approval state: no write tool may
// target agents, approvals, permissions or roles. This is what keeps an agent
// from approving itself or widening its own scope; deciding approvals is a
// human-only endpoint.
func TestNoToolCanManageAgentsApprovalsOrPermissions(t *testing.T) {
	for _, tool := range DefaultRegistry().List() {
		if tool.Risk == RiskRead {
			continue
		}
		switch tool.ObjectType {
		case repository.AgentObjectType, repository.PermissionObjectType, repository.RoleObjectType:
			t.Errorf("write tool %s targets %s", tool.Name, tool.ObjectType)
		}
	}
}

func TestRegistryRejectsDuplicates(t *testing.T) {
	registry := NewRegistry(testTool("a", MCPTierRead))
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration must panic")
		}
	}()
	registry.Register(testTool("a", MCPTierRead))
}

func TestRegistryRejectsInvalidSchema(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("invalid schema must panic")
		}
	}()
	NewRegistry(Tool{Name: "bad", InputSchema: json.RawMessage(`{`), Handler: noopHandler})
}

func TestRegistryListsSorted(t *testing.T) {
	registry := NewRegistry(testTool("b", MCPTierRead), testTool("a", MCPTierRead))
	tools := registry.List()
	if tools[0].Name != "a" || tools[1].Name != "b" {
		t.Fatalf("tools not sorted: %v", tools)
	}
}

func TestRegistryForMCPRespectsTierHierarchy(t *testing.T) {
	registry := NewRegistry(
		testTool("hidden", MCPTierNone),
		testTool("read", MCPTierRead),
		testTool("draft", MCPTierDraft),
		testTool("act", MCPTierAct),
	)

	names := func(tools []Tool) []string {
		out := []string{}
		for _, tool := range tools {
			out = append(out, tool.Name)
		}
		return out
	}

	if got := names(registry.ForMCP(MCPTierRead)); len(got) != 1 || got[0] != "read" {
		t.Fatalf("read tier = %v", got)
	}
	if got := names(registry.ForMCP(MCPTierAct)); len(got) != 3 {
		t.Fatalf("act tier = %v, want read+draft+act", got)
	}
}

func TestRegistryInvokeUnknownTool(t *testing.T) {
	registry := NewRegistry()
	if _, err := registry.Invoke(context.Background(), ToolEnv{}, "nope", nil); err != ErrUnknownTool {
		t.Fatalf("err = %v, want ErrUnknownTool", err)
	}
}

func TestReadToolsAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range ReadTools() {
		if seen[tool.Name] {
			t.Fatalf("duplicate read tool %q", tool.Name)
		}
		seen[tool.Name] = true
		if !json.Valid(tool.InputSchema) {
			t.Fatalf("tool %q has an invalid schema", tool.Name)
		}
		if tool.Risk != RiskRead || tool.MCPTier != MCPTierRead {
			t.Fatalf("tool %q must be a read-tier read tool", tool.Name)
		}
		if tool.Handler == nil {
			t.Fatalf("tool %q has no handler", tool.Name)
		}
	}
	for _, name := range []string{"tasks.get", "tasks.list", "projects.list", "workflows.list", "workspace.members"} {
		if !seen[name] {
			t.Fatalf("read tool %q is missing", name)
		}
	}
}

func TestClampLimit(t *testing.T) {
	if got := clampLimit(0); got != defaultToolLimit {
		t.Fatalf("clampLimit(0) = %d", got)
	}
	if got := clampLimit(500); got != maxToolLimit {
		t.Fatalf("clampLimit(500) = %d", got)
	}
	if got := clampLimit(7); got != 7 {
		t.Fatalf("clampLimit(7) = %d", got)
	}
}
