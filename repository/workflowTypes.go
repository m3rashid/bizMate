package repository

import "time"

// ConditionOperators are the comparisons a condition can use.
var ConditionOperators = []string{
	"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with",
	"gt", "gte", "lt", "lte", "in", "exists", "not_exists", "is_empty",
}

func IsValidConditionOperator(operator string) bool {
	for _, op := range ConditionOperators {
		if op == operator {
			return true
		}
	}
	return false
}

// WorkflowTriggerConfig is the free-form trigger setup (form id, task event,
// schedule interval) stored with the workflow.
type WorkflowTriggerConfig map[string]interface{}

// WorkflowConditionSet is the stored condition tree: groups joined by Match
// ("all"/"any"), each group's conditions joined by its own Match.
type WorkflowConditionSet struct {
	Match  string                   `json:"match"`
	Groups []WorkflowConditionGroup `json:"groups"`
}

type WorkflowConditionGroup struct {
	Match      string              `json:"match"`
	Conditions []WorkflowCondition `json:"conditions"`
}

// WorkflowCondition compares a dotted payload field with a value.
type WorkflowCondition struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Value    interface{} `json:"value"`
}

// WorkflowAction is one ordered step of a workflow.
type WorkflowAction struct {
	Type   string                 `json:"type"`
	Config map[string]interface{} `json:"config"`
}

type WorkflowActionList []WorkflowAction

// WorkflowActionLog is the per-step evidence kept on a run.
type WorkflowActionLog struct {
	Index      int                    `json:"index"`
	Type       string                 `json:"type"`
	Status     string                 `json:"status"`
	Input      map[string]interface{} `json:"input,omitempty"`
	Output     map[string]interface{} `json:"output,omitempty"`
	Error      string                 `json:"error,omitempty"`
	StartedAt  time.Time              `json:"started_at"`
	FinishedAt time.Time              `json:"finished_at"`
}

type WorkflowActionLogList []WorkflowActionLog
