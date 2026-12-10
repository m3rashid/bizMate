package workflow

import (
	"testing"

	"bizMate/repository"
)

func condition(field, operator string, value interface{}) repository.WorkflowCondition {
	return repository.WorkflowCondition{Field: field, Operator: operator, Value: value}
}

func TestEvaluateConditions(t *testing.T) {
	payload := map[string]interface{}{
		"form_title": "Job application",
		"response": map[string]interface{}{
			"score":  float64(8),
			"name":   "Ada",
			"skills": []interface{}{"go", "sql"},
		},
		"status": "todo",
	}

	tests := []struct {
		name string
		set  repository.WorkflowConditionSet
		want bool
	}{
		{name: "no groups always runs", set: repository.WorkflowConditionSet{}, want: true},
		{
			name: "all groups must match",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("response.score", "gte", 5)}},
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("status", "equals", "todo")}},
			}},
			want: true,
		},
		{
			name: "any group may match",
			set: repository.WorkflowConditionSet{Match: "any", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("status", "equals", "done")}},
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("response.name", "equals", "Ada")}},
			}},
			want: true,
		},
		{
			name: "or inside a group",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "any", Conditions: []repository.WorkflowCondition{
					condition("status", "equals", "done"),
					condition("response.score", "gt", 7),
				}},
			}},
			want: true,
		},
		{
			name: "missing field fails equals",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("nope", "equals", "x")}},
			}},
			want: false,
		},
		{
			name: "not_exists on a missing field",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("nope", "not_exists", nil)}},
			}},
			want: true,
		},
		{
			name: "contains on a string",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("form_title", "contains", "application")}},
			}},
			want: true,
		},
		{
			name: "in a list",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("status", "in", []interface{}{"todo", "in_progress"})}},
			}},
			want: true,
		},
		{
			name: "numeric string compares as a number",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("response.score", "lt", "9")}},
			}},
			want: true,
		},
		{
			name: "empty group does not block",
			set: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
				{Match: "all"},
				{Match: "all", Conditions: []repository.WorkflowCondition{condition("status", "equals", "todo")}},
			}},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EvaluateConditions(tt.set, payload); got != tt.want {
				t.Fatalf("EvaluateConditions() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRenderTemplate(t *testing.T) {
	payload := map[string]interface{}{
		"name":      "Ada",
		"task":      map[string]interface{}{"id": "t-1", "priority": float64(2)},
		"missing":   nil,
		"workspace": "w-1",
	}

	cases := map[string]string{
		"Review {{name}}":                     "Review Ada",
		"Task {{task.id}} p{{task.priority}}": "Task t-1 p2",
		"{{unknown.path}} after":              " after",
		"no templates":                        "no templates",
		"{{workspace}}/{{name}}":              "w-1/Ada",
	}
	for input, want := range cases {
		if got := RenderTemplate(input, payload); got != want {
			t.Errorf("RenderTemplate(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTriggerMatches(t *testing.T) {
	form := repository.Workflow{TriggerType: TriggerFormResponse, TriggerConfig: repository.WorkflowTriggerConfig{"form_id": "f-1"}}
	if !triggerMatches(form, map[string]interface{}{"form_id": "f-1"}) {
		t.Fatal("matching form id should fire")
	}
	if triggerMatches(form, map[string]interface{}{"form_id": "f-2"}) {
		t.Fatal("other form id should not fire")
	}

	task := repository.Workflow{TriggerType: TriggerTask, TriggerConfig: repository.WorkflowTriggerConfig{"event": "created"}}
	if !triggerMatches(task, map[string]interface{}{"event": "created"}) {
		t.Fatal("matching task event should fire")
	}
	if triggerMatches(task, map[string]interface{}{"event": "updated"}) {
		t.Fatal("other task event should not fire")
	}
}

func TestHasPermissionLevel(t *testing.T) {
	held := repository.RolePermissions{
		{ObjectType: repository.TaskObjectType, Level: repository.PermissionLevelCreate | repository.PermissionLevelUpdate},
	}
	if !hasPermissionLevel(held, repository.TaskObjectType, repository.PermissionLevelCreate) {
		t.Fatal("combined level should cover create")
	}
	if hasPermissionLevel(held, repository.TaskObjectType, repository.PermissionLevelDelete) {
		t.Fatal("delete was not granted")
	}
	if hasPermissionLevel(held, repository.CalendarEventObjectType, repository.PermissionLevelCreate) {
		t.Fatal("other object type was not granted")
	}

	admin := repository.RolePermissions{
		{ObjectType: repository.WorkspaceObjectType, Level: repository.PermissionLevelAdmin},
	}
	if !hasPermissionLevel(admin, repository.CalendarEventObjectType, repository.PermissionLevelDelete) {
		t.Fatal("workspace admin passes every check")
	}
}

func TestIsPrivateHost(t *testing.T) {
	private := []string{"localhost", "127.0.0.1", "10.1.2.3", "192.168.1.1", "172.16.0.1", "169.254.1.1", "::1", "0.0.0.0"}
	for _, host := range private {
		if !isPrivateHost(host) {
			t.Errorf("isPrivateHost(%q) = false, want true", host)
		}
	}
	public := []string{"example.com", "8.8.8.8", "hooks.slack.com"}
	for _, host := range public {
		if isPrivateHost(host) {
			t.Errorf("isPrivateHost(%q) = true, want false", host)
		}
	}
}

func TestValidateWorkflow(t *testing.T) {
	valid := repository.WorkflowActionList{{Type: ActionNotify, Config: map[string]interface{}{"title": "hi"}}}

	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, valid); err != nil {
		t.Fatalf("valid workflow rejected: %v", err)
	}
	if err := ValidateWorkflow("bogus", nil, repository.WorkflowConditionSet{}, valid); err == nil {
		t.Fatal("unknown trigger accepted")
	}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, repository.WorkflowActionList{}); err == nil {
		t.Fatal("empty actions accepted")
	}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, repository.WorkflowActionList{{Type: "bogus"}}); err == nil {
		t.Fatal("unknown action accepted")
	}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, repository.WorkflowActionList{{Type: ActionWebhook, Config: map[string]interface{}{"url": "ftp://x"}}}); err == nil {
		t.Fatal("non-http webhook accepted")
	}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, repository.WorkflowActionList{{Type: ActionDelay, Config: map[string]interface{}{"minutes": 0}}}); err == nil {
		t.Fatal("zero delay accepted")
	}

	branch := repository.WorkflowActionList{{
		Type: ActionBranch,
		Config: map[string]interface{}{
			"condition": map[string]interface{}{
				"match": "all",
				"groups": []interface{}{map[string]interface{}{
					"match":      "all",
					"conditions": []interface{}{map[string]interface{}{"field": "x", "operator": "equals", "value": 1}},
				}},
			},
			"then": []interface{}{map[string]interface{}{"type": ActionNotify, "config": map[string]interface{}{}}},
		},
	}}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, branch); err != nil {
		t.Fatalf("valid branch rejected: %v", err)
	}
}

func TestTestWorkflow(t *testing.T) {
	wf := repository.Workflow{
		Conditions: repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
			{Match: "all", Conditions: []repository.WorkflowCondition{condition("status", "equals", "new")}},
		}},
		Actions: repository.WorkflowActionList{
			{Type: ActionBranch, Config: map[string]interface{}{
				"condition": map[string]interface{}{
					"match": "all",
					"groups": []interface{}{map[string]interface{}{
						"match":      "all",
						"conditions": []interface{}{map[string]interface{}{"field": "priority", "operator": "gt", "value": 2}},
					}},
				},
				"then": []interface{}{map[string]interface{}{"type": ActionNotify, "config": map[string]interface{}{"title": "high {{status}}"}}},
				"else": []interface{}{map[string]interface{}{"type": ActionStop, "config": map[string]interface{}{}}},
			}},
		},
	}

	result := TestWorkflow(wf, repository.WorkflowTriggerConfig{"status": "new", "priority": 3})
	if !result.ConditionsMatched {
		t.Fatal("conditions should match")
	}
	if len(result.Actions) != 2 || result.Actions[0].Type != ActionBranch || result.Actions[1].Type != ActionNotify {
		t.Fatalf("unexpected simulated actions: %+v", result.Actions)
	}
	if result.Actions[1].Config["title"] != "high new" {
		t.Fatalf("template not rendered: %+v", result.Actions[1].Config)
	}

	skipped := TestWorkflow(wf, repository.WorkflowTriggerConfig{"status": "done"})
	if skipped.ConditionsMatched || len(skipped.Actions) != 0 {
		t.Fatalf("non-matching conditions should run nothing: %+v", skipped)
	}
}

func TestGetTemplate(t *testing.T) {
	for _, template := range Templates {
		if _, ok := GetTemplate(template.ID); !ok {
			t.Errorf("template %q not found", template.ID)
		}
		if err := ValidateWorkflow(template.TriggerType, template.TriggerConfig, template.Conditions, template.Actions); err != nil {
			t.Errorf("template %q is invalid: %v", template.ID, err)
		}
	}
	if _, ok := GetTemplate("nope"); ok {
		t.Fatal("unknown template found")
	}
}
