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

// A tool that delivers attacker-influenceable content to another member must
// keep a human in the loop even when the agent may act within its scope.
func TestNotificationSendNeedsApprovalWithinScope(t *testing.T) {
	tool, ok := DefaultRegistry().Get("notifications.send")
	if !ok {
		t.Fatal("notifications.send is not registered")
	}
	if !needsHumanApproval(tool, "act_within_scope", map[string]bool{}) {
		t.Fatal("notifications.send must require approval under act_within_scope")
	}
}
