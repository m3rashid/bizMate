package repository

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

func filterHas(filter bson.D, key string, want interface{}) bool {
	for _, element := range filter {
		if element.Key == key {
			return element.Value == want
		}
	}
	return false
}

func TestActivityFiltersByAgent(t *testing.T) {
	filter := activityFilters(ActivityFilters{AgentID: "agent-1"})
	if !filterHas(filter, "data.agent_id", "agent-1") {
		t.Fatalf("agent filter missing: %v", filter)
	}

	none := activityFilters(ActivityFilters{})
	if filterHas(none, "data.agent_id", "agent-1") {
		t.Fatal("empty filters must not add an agent clause")
	}
}

func TestActivityFiltersKeepRangeAndCode(t *testing.T) {
	filter := activityFilters(ActivityFilters{AgentID: "agent-1", Code: "agent_created"})
	if !filterHas(filter, "code", "agent_created") {
		t.Fatalf("code filter missing: %v", filter)
	}
}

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
