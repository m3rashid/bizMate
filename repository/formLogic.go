package repository

import (
	"bizMate/i18n"
	"encoding/json"

	"github.com/google/uuid"
)

// FormLogic is the conditional behavior stored on an element's "logic" prop.
// Show and Require apply to any element; Jumps apply to a page break.
type FormLogic struct {
	Show    *WorkflowConditionSet `json:"show,omitempty"`
	Require *WorkflowConditionSet `json:"require,omitempty"`
	Jumps   []FormJump            `json:"jumps,omitempty"`
}

// FormJump routes the flow when its condition matches: Target is a 1-based
// page number, or "end" to finish the form.
type FormJump struct {
	Condition WorkflowConditionSet `json:"condition"`
	Target    interface{}          `json:"target"`
}

const FormJumpEnd = "end"

// FormNotificationRule routes a response to workspace members when its
// condition matches the submitted answers.
type FormNotificationRule struct {
	Condition WorkflowConditionSet `json:"condition"`
	UserIDs   []string             `json:"user_ids"`
}

type FormNotificationRuleList []FormNotificationRule

// ParseFormLogic decodes the element's logic prop. Absent or malformed logic
// decodes to zero values, which means no conditions.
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

// ValidateNotificationRules checks rules before saving: every condition must
// reference a field of the form, and every recipient must be a user id.
func ValidateNotificationRules(lang string, rules FormNotificationRuleList, formBody FormBody) []string {
	names := map[string]bool{}
	collectElementNames(formBody, names)
	errorArr := []string{}
	for _, rule := range rules {
		ruleCondition := rule.Condition
		errorArr = append(errorArr, validateConditionSet(lang, &ruleCondition, names)...)
		for _, userID := range rule.UserIDs {
			if _, err := uuid.Parse(userID); err != nil {
				errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid notification recipient", nil))
			}
		}
	}
	return errorArr
}

func validateConditionSet(lang string, set *WorkflowConditionSet, names map[string]bool) []string {
	if set == nil {
		return nil
	}
	errorArr := []string{}
	if set.Match != "" && set.Match != "all" && set.Match != "any" {
		errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "condition match must be all or any", nil))
	}
	for _, group := range set.Groups {
		if group.Match != "" && group.Match != "all" && group.Match != "any" {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "condition match must be all or any", nil))
		}
		for _, condition := range group.Conditions {
			if condition.Field == "" {
				errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "a condition needs a field", nil))
			} else if !names[condition.Field] {
				errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "a condition references unknown field {{.Field}}",
					map[string]interface{}{"Field": condition.Field}))
			}
			if !IsValidConditionOperator(condition.Operator) {
				errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "unknown condition operator {{.Operator}}",
					map[string]interface{}{"Operator": condition.Operator}))
			}
		}
	}
	return errorArr
}

// validateLogic checks the element's logic prop: conditions must reference
// existing fields with known operators, and jumps must point at real pages.
func (el FormElementType) validateLogic(lang string, names map[string]bool, pageCount int) []string {
	logic := FormLogic{}
	if raw, ok := el.Props["logic"]; ok && raw != nil {
		encoded, _ := json.Marshal(raw)
		if err := json.Unmarshal(encoded, &logic); err != nil {
			return []string{i18n.ToLocalStringInLang(lang, "invalid logic for {{.Element}}", map[string]interface{}{"Element": el.ID})}
		}
	}

	errorArr := validateConditionSet(lang, logic.Show, names)
	errorArr = append(errorArr, validateConditionSet(lang, logic.Require, names)...)
	for _, jump := range logic.Jumps {
		jumpCondition := jump.Condition
		errorArr = append(errorArr, validateConditionSet(lang, &jumpCondition, names)...)
		if jump.EndForm() {
			continue
		}
		target := jump.TargetPage()
		if target < 1 {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "a jump needs a page number or an end target", nil))
		} else if target > pageCount {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "a jump must point at an existing page", nil))
		}
	}
	if len(logic.Jumps) > 0 && el.Name != PageBreak {
		errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "only a page break can jump", nil))
	}

	for _, child := range el.Children {
		errorArr = append(errorArr, child.validateLogic(lang, names, pageCount)...)
	}
	return errorArr
}
