package model

import (
	"encoding/json"
)

// FormLogic is an element's conditional behavior; Show/Require apply anywhere, Jumps to a page break.
type FormLogic struct {
	Show    *WorkflowConditionSet `json:"show,omitempty"`
	Require *WorkflowConditionSet `json:"require,omitempty"`
	Jumps   []FormJump            `json:"jumps,omitempty"`
}

// FormJump routes the flow when its condition matches: a 1-based page number, or "end" to finish.
type FormJump struct {
	Condition WorkflowConditionSet `json:"condition"`
	Target    interface{}          `json:"target"`
}

const FormJumpEnd = "end"

// FormNotificationRule notifies workspace members when its condition matches the submitted answers.
type FormNotificationRule struct {
	Condition WorkflowConditionSet `json:"condition"`
	UserIDs   []string             `json:"user_ids"`
}

type FormNotificationRuleList []FormNotificationRule

// ParseFormLogic decodes the logic prop; absent or malformed logic means no conditions.
func ParseFormLogic(element FormElementType) FormLogic {
	logic := FormLogic{}
	raw, ok := element.Props["logic"]
	if !ok || raw == nil {
		return logic
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return logic
	}
	_ = json.Unmarshal(encoded, &logic)
	return logic
}

// EndForm reports whether the jump finishes the form instead of moving to a page.
func (jump FormJump) EndForm() bool {
	target, ok := jump.Target.(string)
	return ok && target == FormJumpEnd
}

// TargetPage returns the 1-based page a jump targets, or 0 when it ends the form.
func (jump FormJump) TargetPage() int {
	switch target := jump.Target.(type) {
	case float64:
		return int(target)
	case int:
		return target
	}
	return 0
}
