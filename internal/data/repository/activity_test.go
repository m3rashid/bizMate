package repository

import "testing"

func TestAgentEventCodesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, code := range AgentEventCodes {
		if code == "" {
			t.Fatal("empty agent event code")
		}
		if seen[code] {
			t.Fatalf("duplicate agent event code %q", code)
		}
		seen[code] = true
	}
}
