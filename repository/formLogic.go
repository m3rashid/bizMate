package repository

import (
	"encoding/json"

	"github.com/google/uuid"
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

// ValidateNotificationRules checks each condition references a form field and each recipient is a user id.
func ValidateNotificationRules(rules FormNotificationRuleList, formBody FormBody) []FormValidationError {
	names := map[string]bool{}
	collectElementNames(formBody, names)
	errorArr := []FormValidationError{}
	for _, rule := range rules {
		ruleCondition := rule.Condition
		errorArr = append(errorArr, validateConditionSet(&ruleCondition, names)...)
		for _, userID := range rule.UserIDs {
			if _, err := uuid.Parse(userID); err != nil {
				errorArr = append(errorArr, FormValidationError{Key: "invalid notification recipient"})
			}
		}
	}
	return errorArr
}

func validateConditionSet(set *WorkflowConditionSet, names map[string]bool) []FormValidationError {
	if set == nil {
		return nil
	}
	errorArr := []FormValidationError{}
	if set.Match != "" && set.Match != "all" && set.Match != "any" {
		errorArr = append(errorArr, FormValidationError{Key: "condition match must be all or any"})
	}
	for _, group := range set.Groups {
		if group.Match != "" && group.Match != "all" && group.Match != "any" {
			errorArr = append(errorArr, FormValidationError{Key: "condition match must be all or any"})
		}
		for _, condition := range group.Conditions {
			if condition.Field == "" {
				errorArr = append(errorArr, FormValidationError{Key: "a condition needs a field"})
			} else if !names[condition.Field] {
				errorArr = append(errorArr, FormValidationError{Key: "a condition references unknown field {{.Field}}", Params: map[string]interface{}{"Field": condition.Field}})
			}
			if !IsValidConditionOperator(condition.Operator) {
				errorArr = append(errorArr, FormValidationError{Key: "unknown condition operator {{.Operator}}", Params: map[string]interface{}{"Operator": condition.Operator}})
			}
		}
	}
	return errorArr
}

// validateLogic checks conditions reference known fields/operators and jumps point at real pages.
func (el FormElementType) validateLogic(names map[string]bool, pageCount int) []FormValidationError {
	logic := FormLogic{}
	if raw, ok := el.Props["logic"]; ok && raw != nil {
		encoded, _ := json.Marshal(raw)
		if err := json.Unmarshal(encoded, &logic); err != nil {
			return []FormValidationError{FormValidationError{Key: "invalid logic for {{.Element}}", Params: map[string]interface{}{"Element": el.ID}}}
		}
	}

	errorArr := validateConditionSet(logic.Show, names)
	errorArr = append(errorArr, validateConditionSet(logic.Require, names)...)
	for _, jump := range logic.Jumps {
		jumpCondition := jump.Condition
		errorArr = append(errorArr, validateConditionSet(&jumpCondition, names)...)
		if jump.EndForm() {
			continue
		}
		target := jump.TargetPage()
		if target < 1 {
			errorArr = append(errorArr, FormValidationError{Key: "a jump needs a page number or an end target"})
		} else if target > pageCount {
			errorArr = append(errorArr, FormValidationError{Key: "a jump must point at an existing page"})
		}
	}
	if len(logic.Jumps) > 0 && el.Name != PageBreak {
		errorArr = append(errorArr, FormValidationError{Key: "only a page break can jump"})
	}

	for _, child := range el.Children {
		errorArr = append(errorArr, child.validateLogic(names, pageCount)...)
	}
	return errorArr
}
