package agents

import (
	"errors"
	"testing"
)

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

func TestPrepareWrite(t *testing.T) {
	create := Tool{Risk: RiskLowWrite, ObjectType: "task", Undo: UndoDelete}

	env, needsApproval, err := PrepareWrite(ToolEnv{}, create, "act_within_scope", map[string]bool{})
	if err != nil || needsApproval {
		t.Fatalf("needsApproval=%v err=%v, want false/nil", needsApproval, err)
	}
	if env.ObjectID == [16]byte{} {
		t.Fatal("an executing create must get its object id up front")
	}

	if _, needsApproval, _ := PrepareWrite(ToolEnv{}, create, "ask", map[string]bool{}); !needsApproval {
		t.Fatal("ask policy must propose")
	}
	if _, needsApproval, _ := PrepareWrite(ToolEnv{}, create, "act_within_scope", map[string]bool{"task": true}); !needsApproval {
		t.Fatal("an approval-floor object must propose")
	}

	// read-only is a hard stop, not a proposal: nothing may be created or edited
	_, _, err = PrepareWrite(ToolEnv{}, create, "read_only", map[string]bool{})
	var denied *DeniedError
	if !errors.As(err, &denied) || denied.Reason != ReasonReadOnlyAgent {
		t.Fatalf("read-only write err = %v, want DeniedError(%s)", err, ReasonReadOnlyAgent)
	}
	if _, _, err := PrepareWrite(ToolEnv{}, Tool{Risk: RiskRead}, "read_only", map[string]bool{}); err != nil {
		t.Fatalf("read-only read err = %v, want nil", err)
	}
}

// A tool sending attacker-influenceable content to another member must keep a human in the loop, even within scope.
func TestNotificationSendNeedsApprovalWithinScope(t *testing.T) {
	tool, ok := DefaultRegistry().Get("notifications.send")
	if !ok {
		t.Fatal("notifications.send is not registered")
	}
	if !needsHumanApproval(tool, "act_within_scope", map[string]bool{}) {
		t.Fatal("notifications.send must require approval under act_within_scope")
	}
}
