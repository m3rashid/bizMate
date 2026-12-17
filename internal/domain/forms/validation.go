package forms

import (
	"encoding/json"
	"reflect"

	"bizMate/internal/domain/model"

	"github.com/google/uuid"
)

// Prop type markers mirror the schema stored in model.ElementPropsMap.
const (
	propString      string = "string"
	propNumber      string = "number"
	propStringArray string = "options"
	propTextarea    string = "textArea"
)

var propBoolean bool = false

func isNumberProp(value interface{}) bool {
	switch value.(type) {
	case int, int32, int64, float32, float64:
		return true
	}
	return false
}

func validateFormElementInstance(el model.FormElementType) []model.FormValidationError {
	errorArr := []model.FormValidationError{}
	elementProps := el.Props
	supportedProps := el.Name.GetSupportedProps()

	if _, ok := el.Props["name"]; el.Name.IsFormInputElement() && !ok {
		errorArr = append(errorArr, model.FormValidationError{Key: "name attribute not present in {{.Element}}", Params: map[string]interface{}{"Element": el.ID + "_" + string(el.Name)}})
	}

	if len(el.Children) > 0 {
		for _, formElement := range el.Children {
			errorArr = append(errorArr, validateFormElementInstance(formElement)...)
		}
	}

	for propName, propValueType := range supportedProps {
		if _, ok := elementProps[propName]; !ok {
			continue
		}

		if (propValueType == propString || propValueType == propTextarea) && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf("") {
			errorArr = append(errorArr, model.FormValidationError{Key: "invalid data type for {{.Prop}}", Params: map[string]interface{}{"Prop": propName}})
		} else if propValueType == propNumber && !isNumberProp(elementProps[propName]) {
			errorArr = append(errorArr, model.FormValidationError{Key: "invalid data type for {{.Prop}}", Params: map[string]interface{}{"Prop": propName}})
		} else if propValueType == propBoolean && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf(true) {
			errorArr = append(errorArr, model.FormValidationError{Key: "invalid data type for {{.Prop}}", Params: map[string]interface{}{"Prop": propName}})
		} else if propValueType == propStringArray && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf([]interface{}{}) {
			errorArr = append(errorArr, model.FormValidationError{Key: "invalid data type for {{.Prop}}", Params: map[string]interface{}{"Prop": propName}})
		}
	}

	if el.Name == model.SingleSelectInput || el.Name == model.RadioInput || el.Name == model.MultiSelectInput {
		options, ok := elementProps["options"].([]interface{})
		if !ok || len(options) == 0 {
			errorArr = append(errorArr, model.FormValidationError{Key: "options are required for {{.Element}}", Params: map[string]interface{}{"Element": el.ID + "_" + string(el.Name)}})
		} else {
			for _, option := range options {
				if value, ok := option.(string); ok && value != "" {
					continue
				}
				if option, ok := option.(map[string]interface{}); ok {
					if value, ok := option["value"].(string); ok && value != "" {
						continue
					}
				}
				errorArr = append(errorArr, model.FormValidationError{Key: "invalid option for {{.Element}}", Params: map[string]interface{}{"Element": el.ID + "_" + string(el.Name)}})
				break
			}
		}
	}

	return errorArr
}

func collectElementNames(els []model.FormElementType, names map[string]bool) {
	for _, el := range els {
		if name, ok := el.Props["name"].(string); ok && name != "" {
			names[name] = true
		}
		collectElementNames(el.Children, names)
	}
}

// countPages counts the pages a form body renders as: one more than its page breaks.
func countPages(els []model.FormElementType) int {
	pages := 1
	var walk func([]model.FormElementType)
	walk = func(items []model.FormElementType) {
		for _, el := range items {
			if el.Name == model.PageBreak {
				pages++
			}
			walk(el.Children)
		}
	}
	walk(els)
	return pages
}

// FieldNames flattens the form body into field names, mirroring the keys responses are submitted under.
func FieldNames(formBody model.FormBody) []string {
	names := []string{}
	var walk func(model.FormBody)
	walk = func(elements model.FormBody) {
		for _, element := range elements {
			if name, ok := element.Props["name"].(string); ok && name != "" {
				names = append(names, name)
			}
			walk(element.Children)
		}
	}
	walk(formBody)
	return names
}

func ValidateFormBodyMeta(els []model.FormElementType) [][]model.FormValidationError {
	validationErrors := [][]model.FormValidationError{}

	names := map[string]bool{}
	collectElementNames(els, names)
	pageCount := countPages(els)

	for _, elementInstance := range els {
		validErr := validateFormElementInstance(elementInstance)
		validErr = append(validErr, validateLogic(elementInstance, names, pageCount)...)
		if len(validErr) > 0 {
			validationErrors = append(validationErrors, validErr)
		}
	}
	return validationErrors
}

// ValidateNotificationRules checks each condition references a form field and each recipient is a user id.
func ValidateNotificationRules(rules model.FormNotificationRuleList, formBody model.FormBody) []model.FormValidationError {
	names := map[string]bool{}
	collectElementNames(formBody, names)
	errorArr := []model.FormValidationError{}
	for _, rule := range rules {
		ruleCondition := rule.Condition
		errorArr = append(errorArr, validateConditionSet(&ruleCondition, names)...)
		for _, userID := range rule.UserIDs {
			if _, err := uuid.Parse(userID); err != nil {
				errorArr = append(errorArr, model.FormValidationError{Key: "invalid notification recipient"})
			}
		}
	}
	return errorArr
}

func validateConditionSet(set *model.WorkflowConditionSet, names map[string]bool) []model.FormValidationError {
	if set == nil {
		return nil
	}
	errorArr := []model.FormValidationError{}
	if set.Match != "" && set.Match != "all" && set.Match != "any" {
		errorArr = append(errorArr, model.FormValidationError{Key: "condition match must be all or any"})
	}
	for _, group := range set.Groups {
		if group.Match != "" && group.Match != "all" && group.Match != "any" {
			errorArr = append(errorArr, model.FormValidationError{Key: "condition match must be all or any"})
		}
		for _, condition := range group.Conditions {
			if condition.Field == "" {
				errorArr = append(errorArr, model.FormValidationError{Key: "a condition needs a field"})
			} else if !names[condition.Field] {
				errorArr = append(errorArr, model.FormValidationError{Key: "a condition references unknown field {{.Field}}", Params: map[string]interface{}{"Field": condition.Field}})
			}
			if !model.IsValidConditionOperator(condition.Operator) {
				errorArr = append(errorArr, model.FormValidationError{Key: "unknown condition operator {{.Operator}}", Params: map[string]interface{}{"Operator": condition.Operator}})
			}
		}
	}
	return errorArr
}

// validateLogic checks conditions reference known fields/operators and jumps point at real pages.
func validateLogic(el model.FormElementType, names map[string]bool, pageCount int) []model.FormValidationError {
	logic := model.FormLogic{}
	if raw, ok := el.Props["logic"]; ok && raw != nil {
		encoded, _ := json.Marshal(raw)
		if err := json.Unmarshal(encoded, &logic); err != nil {
			return []model.FormValidationError{{Key: "invalid logic for {{.Element}}", Params: map[string]interface{}{"Element": el.ID}}}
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
			errorArr = append(errorArr, model.FormValidationError{Key: "a jump needs a page number or an end target"})
		} else if target > pageCount {
			errorArr = append(errorArr, model.FormValidationError{Key: "a jump must point at an existing page"})
		}
	}
	if len(logic.Jumps) > 0 && el.Name != model.PageBreak {
		errorArr = append(errorArr, model.FormValidationError{Key: "only a page break can jump"})
	}

	for _, child := range el.Children {
		errorArr = append(errorArr, validateLogic(child, names, pageCount)...)
	}
	return errorArr
}
