package workflow

import (
	"fmt"

	"bizMate/repository"
)

// TestRunResult is what the builder shows for a dry run: whether conditions
// matched and which actions would fire, with templates rendered against the
// sample payload.
type TestRunResult struct {
	ConditionsMatched bool             `json:"conditions_matched"`
	FailedConditions  []ConditionCheck `json:"failed_conditions"`
	Actions           []TestAction     `json:"actions"`
}

type TestAction struct {
	Type   string                 `json:"type"`
	Status string                 `json:"status"`
	Config map[string]interface{} `json:"config,omitempty"`
	Note   string                 `json:"note,omitempty"`
}

// ConditionCheck explains one condition that did not match: what was compared
// and what the payload actually held.
type ConditionCheck struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Expected interface{} `json:"expected"`
	Actual   interface{} `json:"actual"`
	Exists   bool        `json:"exists"`
}

// TestWorkflow simulates a workflow against sample data without side effects.
func TestWorkflow(wf repository.Workflow, payload repository.WorkflowTriggerConfig) TestRunResult {
	result := TestRunResult{
		ConditionsMatched: EvaluateConditions(wf.Conditions, payload),
		FailedConditions:  []ConditionCheck{},
		Actions:           []TestAction{},
	}
	if !result.ConditionsMatched {
		result.FailedConditions = ExplainConditions(wf.Conditions, payload)
		return result
	}
	simulateActions(&result, wf.Actions, payload, 0)
	return result
}

// ExplainConditions lists the conditions that did not match, so a failed test
// run can name the field, the operator, the expected and the actual value.
func ExplainConditions(set repository.WorkflowConditionSet, payload map[string]interface{}) []ConditionCheck {
	checks := []ConditionCheck{}
	for _, group := range set.Groups {
		for _, condition := range group.Conditions {
			if EvaluateCondition(condition, payload) {
				continue
			}
			actual, exists := LookupPath(payload, condition.Field)
			checks = append(checks, ConditionCheck{
				Field:    condition.Field,
				Operator: condition.Operator,
				Expected: condition.Value,
				Actual:   actual,
				Exists:   exists,
			})
		}
	}
	return checks
}

func simulateActions(result *TestRunResult, actions repository.WorkflowActionList, payload map[string]interface{}, depth int) {
	if depth > maxActionsPerRun {
		return
	}
	for i := 0; i < len(actions) && i < maxActionsPerRun; i++ {
		action := actions[i]
		rendered := renderConfig(action.Config, payload)
		switch action.Type {
		case ActionBranch:
			condition, _ := configConditionSet(action.Config, "condition")
			taken := "else"
			nested := configActions(action.Config, "else")
			if EvaluateConditions(condition, payload) {
				taken = "then"
				nested = configActions(action.Config, "then")
			}
			result.Actions = append(result.Actions, TestAction{
				Type: action.Type, Status: "would_run", Config: rendered,
				Note: fmt.Sprintf("branch takes %q with %d action(s)", taken, len(nested)),
			})
			simulateActions(result, nested, payload, depth+1)
		case ActionStop:
			result.Actions = append(result.Actions, TestAction{Type: action.Type, Status: "would_run", Config: rendered})
			return
		case ActionDelay:
			result.Actions = append(result.Actions, TestAction{
				Type: action.Type, Status: "would_run", Config: rendered,
				Note: fmt.Sprintf("run pauses for %d minute(s)", configInt(action.Config, "minutes", 0)),
			})
		default:
			result.Actions = append(result.Actions, TestAction{Type: action.Type, Status: "would_run", Config: rendered})
		}
	}
}

func renderConfig(config map[string]interface{}, payload map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(config))
	for key, value := range config {
		if text, ok := value.(string); ok {
			out[key] = RenderTemplate(text, payload)
			continue
		}
		out[key] = value
	}
	return out
}
