package agents

import (
	"strings"
	"testing"
)

// TestEveryToolBindsItsAuthoritativeSource is the drift guard: every registered
// tool must come from its module's authoritative implementation, and every
// exception must be a real tool with a stated reason.
func TestEveryToolBindsItsAuthoritativeSource(t *testing.T) {
	manifest := map[string]ToolSource{}
	for _, entry := range toolManifest {
		if entry.Authoritative == "" {
			t.Errorf("module %q: empty authoritative path", entry.Module)
		}
		if _, duplicate := manifest[entry.Module]; duplicate {
			t.Errorf("module %q listed twice", entry.Module)
		}
		manifest[entry.Module] = entry
	}

	registered := map[string]bool{}
	for _, tool := range DefaultRegistry().List() {
		registered[tool.Name] = true
		if tool.Source == "" {
			t.Errorf("tool %s has no source; register it through the tool factory", tool.Name)
			continue
		}

		entry, ok := manifest[moduleOf(tool.Name)]
		if !ok {
			t.Errorf("tool %s: module %q has no manifest entry", tool.Name, moduleOf(tool.Name))
			continue
		}
		if withinPackage(tool.Source, entry.Authoritative) {
			continue
		}
		if reason := entry.Exceptions[tool.Name]; reason != "" {
			continue
		}
		t.Errorf("tool %s is bound from %s, outside the authoritative %s for module %q; migrate it or add a manifest exception with a reason",
			tool.Name, tool.Source, entry.Authoritative, entry.Module)
	}

	// an exception that outlives its tool is stale scope in the other direction
	for _, entry := range toolManifest {
		for name := range entry.Exceptions {
			if !registered[name] {
				t.Errorf("manifest exception %q (module %q) names no registered tool", name, entry.Module)
			}
		}
	}
}

// withinPackage is a package check, not a string prefix: bizMate/agents must
// not match bizMate/agentsX.
func withinPackage(source, pkg string) bool {
	return source == pkg || strings.HasPrefix(source, pkg+".")
}
