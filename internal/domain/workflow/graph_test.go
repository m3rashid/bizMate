package workflow

import (
	"testing"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"

	"github.com/jackc/pgx/v5/pgtype"
)

func graphNode(id, actionType string) WorkflowNode {
	return WorkflowNode{ID: id, Type: actionType}
}

func TestValidateGraph(t *testing.T) {
	valid := WorkflowGraph{
		Nodes: []WorkflowNode{
			graphNode("start", ActionNotify),
			graphNode("left", ActionCreateTask),
			func() WorkflowNode {
				n := graphNode("right", ActionWebhook)
				n.Config = map[string]interface{}{"url": "https://example.com/hook"}
				return n
			}(),
			graphNode("join", ActionNotify),
		},
		Edges: []WorkflowEdge{
			{From: "start", To: "left"},
			{From: "start", To: "right"},
			{From: "left", To: "join"},
			{From: "right", To: "join"},
		},
	}
	if err := ValidateGraph(valid); err != nil {
		t.Fatalf("valid graph rejected: %v", err)
	}

	cases := map[string]WorkflowGraph{
		"empty": {
			Nodes: []WorkflowNode{},
		},
		"duplicate node": {
			Nodes: []WorkflowNode{graphNode("a", ActionNotify), graphNode("a", ActionNotify)},
		},
		"unknown type": {
			Nodes: []WorkflowNode{graphNode("a", "teleport")},
		},
		"branch node": {
			Nodes: []WorkflowNode{graphNode("a", ActionBranch)},
		},
		"dangling edge": {
			Nodes: []WorkflowNode{graphNode("a", ActionNotify)},
			Edges: []WorkflowEdge{{From: "a", To: "missing"}},
		},
		"self loop": {
			Nodes: []WorkflowNode{graphNode("a", ActionNotify)},
			Edges: []WorkflowEdge{{From: "a", To: "a"}},
		},
		"cycle": {
			Nodes: []WorkflowNode{graphNode("a", ActionNotify), graphNode("b", ActionNotify), graphNode("c", ActionNotify)},
			Edges: []WorkflowEdge{{From: "a", To: "b"}, {From: "b", To: "c"}, {From: "c", To: "a"}},
		},
		"duplicate edge": {
			Nodes: []WorkflowNode{graphNode("a", ActionNotify), graphNode("b", ActionNotify)},
			Edges: []WorkflowEdge{{From: "a", To: "b"}, {From: "a", To: "b"}},
		},
		"bad join": {
			Nodes: []WorkflowNode{{ID: "a", Type: ActionNotify, Join: "most"}},
		},
		"invalid edge condition": {
			Nodes: []WorkflowNode{graphNode("a", ActionNotify), graphNode("b", ActionNotify)},
			Edges: []WorkflowEdge{{From: "a", To: "b", When: &model.WorkflowConditionSet{
				Groups: []model.WorkflowConditionGroup{{Conditions: []model.WorkflowCondition{{Field: "", Operator: "equals"}}}},
			}}},
		},
	}
	for name, graph := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateGraph(graph); err == nil {
				t.Fatal("invalid graph accepted")
			}
		})
	}
}

func TestGraphRootsAndJoins(t *testing.T) {
	graph := WorkflowGraph{
		Nodes: []WorkflowNode{
			graphNode("a", ActionNotify),
			graphNode("b", ActionNotify),
			{ID: "join", Type: ActionNotify, Join: "any"},
		},
		Edges: []WorkflowEdge{{From: "a", To: "join"}, {From: "b", To: "join"}},
	}
	roots := graph.Roots()
	if len(roots) != 2 || roots[0] != "a" || roots[1] != "b" {
		t.Fatalf("unexpected roots: %v", roots)
	}
	if nodeJoin(graph, "join") != "any" {
		t.Fatal("join=any not honored")
	}
	if nodeJoin(graph, "a") != "all" {
		t.Fatal("default join should be all")
	}
}

func TestSummarizeNodes(t *testing.T) {
	resume := pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true}

	summary := summarizeNodes([]repository.WorkflowRunNode{
		{Status: "success"},
		{Status: "pending"},
		{Status: "queued"},
		{Status: "waiting", ResumeAt: resume},
		{Status: "waiting", ResumeAt: pgtype.Timestamptz{Time: resume.Time.Add(time.Hour), Valid: true}},
	})
	if summary.active != 1 || summary.waiting != 2 || summary.failed {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if !summary.earliestResume.Valid || !summary.earliestResume.Time.Equal(resume.Time) {
		t.Fatalf("earliest resume = %v, want %v", summary.earliestResume, resume)
	}

	// only pending and finished nodes: nothing is active, so the run may finalize
	summary = summarizeNodes([]repository.WorkflowRunNode{{Status: "pending"}, {Status: "skipped"}, {Status: "failed"}})
	if summary.active != 0 || summary.waiting != 0 || !summary.failed {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestWithNamedStepResult(t *testing.T) {
	payload := map[string]interface{}{"name": "Ada"}
	payload = withNamedStepResult(payload, "webhook", map[string]interface{}{"status_code": float64(200)})
	payload = withNamedStepResult(payload, "empty", nil)

	if got := RenderTemplate("{{steps.webhook.status_code}}", payload); got != "200" {
		t.Fatalf("named steps context rendered %q", got)
	}
	if EvaluateCondition(condition("steps.webhook.status_code", "equals", 200), payload) != true {
		t.Fatal("a condition could not see a named step output")
	}
}
