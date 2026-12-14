package agents

import "testing"

func TestNeedsHumanApproval(t *testing.T) {
	floor := map[string]bool{"workflow": true}
	cases := []struct {
		name   string
		tool   Tool
		policy string
		want   bool
	}{
		{"read never asks", Tool{Risk: RiskRead, ObjectType: "task"}, "read_only", false},
		{"ask policy", Tool{Risk: RiskLowWrite, ObjectType: "task"}, "ask", true},
		{"read-only policy", Tool{Risk: RiskLowWrite, ObjectType: "task"}, "read_only", true},
		{"act within scope", Tool{Risk: RiskLowWrite, ObjectType: "task"}, "act_within_scope", false},
		{"act within scope, high risk", Tool{Risk: RiskHighWrite, ObjectType: "task"}, "act_within_scope", true},
		{"act within scope, floor object", Tool{Risk: RiskLowWrite, ObjectType: "workflow"}, "act_within_scope", true},
	}
	for _, tt := range cases {
		if got := needsHumanApproval(tt.tool, tt.policy, floor); got != tt.want {
			t.Errorf("%s: got %v want %v", tt.name, got, tt.want)
		}
	}
}
