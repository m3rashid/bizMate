package workflow

import (
	"context"
	"errors"
	"testing"
	"time"

	"bizMate/repository"

	"github.com/jackc/pgx/v5/pgtype"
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

func TestSafeDialContextRefusesPrivateTargets(t *testing.T) {
	for _, address := range []string{"127.0.0.1:80", "localhost:80", "[::1]:80", "169.254.169.254:80"} {
		if _, err := safeDialContext(context.Background(), "tcp", address); err == nil {
			t.Errorf("safeDialContext(%q) connected, want refusal", address)
		}
	}
}

func TestRetry(t *testing.T) {
	retryBaseDelay = 0
	defer func() { retryBaseDelay = time.Second }()

	attempts := 0
	if err := retry(context.Background(), 3, func() error {
		attempts++
		if attempts < 3 {
			return errors.New("transient")
		}
		return nil
	}); err != nil || attempts != 3 {
		t.Fatalf("retry did not recover: attempts=%d err=%v", attempts, err)
	}

	if err := retry(context.Background(), 2, func() error { return errors.New("always") }); err == nil {
		t.Fatal("retry gave up silently")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := retry(ctx, 3, func() error { return errors.New("transient") }); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled retry returned %v", err)
	}
}

func TestScheduleSlot(t *testing.T) {
	mustTime := func(s string) time.Time {
		parsed, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	at := func(s string) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: mustTime(s), Valid: true}
	}

	interval := repository.Workflow{
		TriggerType:   TriggerSchedule,
		TriggerConfig: repository.WorkflowTriggerConfig{"interval_minutes": float64(30)},
		LastRunAt:     at("2026-12-10T10:00:00Z"),
	}
	if _, due := scheduleSlot(interval, mustTime("2026-12-10T10:20:00Z")); due {
		t.Fatal("interval ran before its interval elapsed")
	}
	if key, due := scheduleSlot(interval, mustTime("2026-12-10T10:30:00Z")); !due || key == "" {
		t.Fatal("interval did not run when due")
	}

	// 09:00 Asia/Kolkata is 03:30 UTC
	daily := repository.Workflow{
		TriggerType:   TriggerSchedule,
		TriggerConfig: repository.WorkflowTriggerConfig{"mode": "daily", "time": "09:00", "timezone": "Asia/Kolkata"},
		CreatedAt:     at("2026-12-01T00:00:00Z"),
		LastRunAt:     at("2026-12-09T03:30:00Z"), // yesterday's slot
	}
	if _, due := scheduleSlot(daily, mustTime("2026-12-10T03:00:00Z")); due {
		t.Fatal("daily ran before its time of day")
	}
	if _, due := scheduleSlot(daily, mustTime("2026-12-10T03:30:00Z")); !due {
		t.Fatal("daily did not run after its time of day")
	}
	daily.LastRunAt = at("2026-12-10T03:30:00Z")
	if _, due := scheduleSlot(daily, mustTime("2026-12-10T04:00:00Z")); due {
		t.Fatal("daily ran twice for the same slot")
	}

	daily.LastRunAt = pgtype.Timestamptz{}
	daily.CreatedAt = at("2026-12-10T05:00:00Z") // after today's slot
	if _, due := scheduleSlot(daily, mustTime("2026-12-10T06:00:00Z")); due {
		t.Fatal("daily fired a slot from before it existed")
	}

	// 2026-12-10 is a Thursday; the next Monday is 2026-12-14
	weekly := repository.Workflow{
		TriggerType:   TriggerSchedule,
		TriggerConfig: repository.WorkflowTriggerConfig{"mode": "weekly", "weekday": float64(1), "time": "09:00", "timezone": "UTC"},
		CreatedAt:     at("2026-12-01T00:00:00Z"),
		LastRunAt:     at("2026-12-07T09:00:00Z"), // last Monday's slot
	}
	if _, due := scheduleSlot(weekly, mustTime("2026-12-10T10:00:00Z")); due {
		t.Fatal("weekly ran on the wrong weekday")
	}
	if _, due := scheduleSlot(weekly, mustTime("2026-12-14T09:30:00Z")); !due {
		t.Fatal("weekly did not run on its weekday after its time")
	}
}

func TestValidateScheduleConfig(t *testing.T) {
	action := repository.WorkflowActionList{{Type: ActionNotify, Config: map[string]interface{}{}}}
	valid := []repository.WorkflowTriggerConfig{
		{"mode": "interval", "interval_minutes": float64(15)},
		{"mode": "daily", "time": "09:00", "timezone": "Asia/Kolkata"},
		{"mode": "weekly", "weekday": float64(7), "time": "18:30", "timezone": "UTC"},
	}
	for _, config := range valid {
		if err := ValidateWorkflow(TriggerSchedule, config, repository.WorkflowConditionSet{}, action); err != nil {
			t.Errorf("valid schedule %v rejected: %v", config, err)
		}
	}

	invalid := []repository.WorkflowTriggerConfig{
		{"mode": "yearly"},
		{"mode": "daily", "time": "25:00"},
		{"mode": "daily", "timezone": "Mars/Olympus"},
		{"mode": "weekly", "weekday": float64(9)},
	}
	for _, config := range invalid {
		if err := ValidateWorkflow(TriggerSchedule, config, repository.WorkflowConditionSet{}, action); err == nil {
			t.Errorf("invalid schedule %v accepted", config)
		}
	}
}

func TestParseEventStart(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		raw  string
		want time.Time
	}{
		{"2026-01-15T10:30:00Z", time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)},
		{"2026-01-15T10:30:00+05:30", time.Date(2026, 1, 15, 5, 0, 0, 0, time.UTC)},
		{"2026-01-15T10:30", time.Date(2026, 1, 15, 10, 30, 0, 0, kolkata)},
		{"2026-01-15 10:30", time.Date(2026, 1, 15, 10, 30, 0, 0, kolkata)},
		{"2026-01-15", time.Date(2026, 1, 15, 9, 0, 0, 0, kolkata)},
	}
	for _, tc := range cases {
		got, err := parseEventStart(tc.raw, kolkata)
		if err != nil {
			t.Errorf("parseEventStart(%q) error: %v", tc.raw, err)
			continue
		}
		if !got.Equal(tc.want) {
			t.Errorf("parseEventStart(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
	if _, err := parseEventStart("next tuesday", kolkata); err == nil {
		t.Fatal("unparseable start time accepted")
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

	event := repository.WorkflowActionList{{Type: ActionCreateEvent, Config: map[string]interface{}{"start_time": "2026-01-15 10:00", "timezone": "Asia/Kolkata"}}}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, event); err != nil {
		t.Fatalf("valid event action rejected: %v", err)
	}
	templated := repository.WorkflowActionList{{Type: ActionCreateEvent, Config: map[string]interface{}{"start_time": "{{response.date}}"}}}
	if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, templated); err != nil {
		t.Fatalf("templated event action rejected: %v", err)
	}
	for _, actions := range []repository.WorkflowActionList{
		{{Type: ActionCreateEvent, Config: map[string]interface{}{}}},
		{{Type: ActionCreateEvent, Config: map[string]interface{}{"start_time": "tomorrow"}}},
		{{Type: ActionCreateEvent, Config: map[string]interface{}{"start_time": "2026-01-15", "timezone": "Mars/Olympus"}}},
	} {
		if err := ValidateWorkflow(TriggerManual, nil, repository.WorkflowConditionSet{}, actions); err == nil {
			t.Fatalf("invalid event action accepted: %v", actions)
		}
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
	if len(skipped.FailedConditions) != 1 || skipped.FailedConditions[0].Field != "status" || skipped.FailedConditions[0].Actual != "done" {
		t.Fatalf("skipped run should explain the failing condition: %+v", skipped.FailedConditions)
	}
}

func TestExplainConditions(t *testing.T) {
	set := repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{
		{Match: "all", Conditions: []repository.WorkflowCondition{
			condition("status", "equals", "new"),
			condition("missing", "exists", nil),
			condition("score", "gt", 5),
		}},
	}}
	checks := ExplainConditions(set, map[string]interface{}{"status": "done", "score": float64(8)})
	if len(checks) != 2 {
		t.Fatalf("got %d checks, want 2: %+v", len(checks), checks)
	}
	if checks[0].Field != "status" || checks[0].Expected != "new" || checks[0].Actual != "done" || !checks[0].Exists {
		t.Fatalf("unexpected first check: %+v", checks[0])
	}
	if checks[1].Field != "missing" || checks[1].Exists {
		t.Fatalf("missing field should be reported as absent: %+v", checks[1])
	}
}

func TestWithStepResult(t *testing.T) {
	payload := map[string]interface{}{"name": "Ada"}
	payload = withStepResult(payload, 0, map[string]interface{}{"task_id": "t-1"})
	payload = withStepResult(payload, 2, map[string]interface{}{"status_code": float64(200)})
	payload = withStepResult(payload, 1, nil) // a step without output adds nothing

	if got := RenderTemplate("{{steps.1.task_id}}/{{steps.3.status_code}}", payload); got != "t-1/200" {
		t.Fatalf("steps context rendered %q", got)
	}
	if EvaluateCondition(condition("steps.1.task_id", "equals", "t-1"), payload) != true {
		t.Fatal("a condition could not see an earlier step's output")
	}
}

func TestRetryPolicy(t *testing.T) {
	if !isRetryableAction(ActionWebhook, errors.New("connection reset")) {
		t.Fatal("webhook errors should be retryable")
	}
	if isRetryableAction(ActionCreateTask, errors.New("task title is required")) {
		t.Fatal("validation errors should not be retryable")
	}
	if !isRetryableAction(ActionCreateTask, context.DeadlineExceeded) {
		t.Fatal("a deadline exceeded error should be retryable")
	}
	if retryBackoff(1) != time.Minute || retryBackoff(3) != 4*time.Minute {
		t.Fatalf("unexpected backoff: %v %v", retryBackoff(1), retryBackoff(3))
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
