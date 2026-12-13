package workflow

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"bizMate/repository"
)

// LookupPath resolves a dotted path ("response.score", "trigger.task_id")
// against the trigger payload. The "trigger." prefix is optional.
func LookupPath(payload map[string]interface{}, path string) (interface{}, bool) {
	path = strings.TrimPrefix(strings.TrimSpace(path), "trigger.")
	if path == "" {
		return payload, true
	}
	var current interface{} = payload
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]interface{})
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

// EvaluateConditions applies the stored tree: root Match joins groups, each
// group's Match joins its conditions. No groups means "always run".
func EvaluateConditions(set repository.WorkflowConditionSet, payload map[string]interface{}) bool {
	if len(set.Groups) == 0 {
		return true
	}
	any := strings.EqualFold(set.Match, "any")
	for _, group := range set.Groups {
		if len(group.Conditions) == 0 {
			continue
		}
		groupAny := strings.EqualFold(group.Match, "any")
		groupMatched := !groupAny
		for _, condition := range group.Conditions {
			matched := EvaluateCondition(condition, payload)
			if groupAny {
				groupMatched = groupMatched || matched
			} else {
				groupMatched = groupMatched && matched
			}
		}
		if any && groupMatched {
			return true
		}
		if !any && !groupMatched {
			return false
		}
	}
	return !any
}

func EvaluateCondition(condition repository.WorkflowCondition, payload map[string]interface{}) bool {
	actual, exists := LookupPath(payload, condition.Field)
	operator := condition.Operator
	if operator == "" {
		operator = "equals"
	}

	switch operator {
	case "exists":
		return exists && actual != nil
	case "not_exists":
		return !exists || actual == nil
	case "is_empty":
		return !exists || isEmptyValue(actual)
	}
	if !exists {
		return false
	}

	switch operator {
	case "equals":
		return valuesEqual(actual, condition.Value)
	case "not_equals":
		return !valuesEqual(actual, condition.Value)
	case "contains":
		return strings.Contains(toString(actual), toString(condition.Value))
	case "not_contains":
		return !strings.Contains(toString(actual), toString(condition.Value))
	case "starts_with":
		return strings.HasPrefix(toString(actual), toString(condition.Value))
	case "ends_with":
		return strings.HasSuffix(toString(actual), toString(condition.Value))
	case "in":
		return valueInList(actual, condition.Value)
	case "gt", "gte", "lt", "lte":
		left, leftOk := toNumber(actual)
		right, rightOk := toNumber(condition.Value)
		if !leftOk || !rightOk {
			return false
		}
		switch operator {
		case "gt":
			return left > right
		case "gte":
			return left >= right
		case "lt":
			return left < right
		default:
			return left <= right
		}
	}
	return false
}

func valuesEqual(left, right interface{}) bool {
	if l, ok := toNumber(left); ok {
		if r, ok := toNumber(right); ok {
			return l == r
		}
	}
	return toString(left) == toString(right)
}

func valueInList(actual, list interface{}) bool {
	switch items := list.(type) {
	case []interface{}:
		for _, item := range items {
			if valuesEqual(actual, item) {
				return true
			}
		}
		return false
	case []string:
		for _, item := range items {
			if valuesEqual(actual, item) {
				return true
			}
		}
		return false
	}
	return valuesEqual(actual, list)
}

func isEmptyValue(value interface{}) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []interface{}:
		return len(v) == 0
	case map[string]interface{}:
		return len(v) == 0
	}
	return false
}

func toNumber(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	}
	return 0, false
}

func toString(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(raw)
	}
}

// withStepResult exposes an action's output to later conditions and templates
// as steps.<1-based action number>.<key>. The action number matches the run
// history, and log indexes are stable even after a branch splices its actions.
func withStepResult(payload map[string]interface{}, index int, output map[string]interface{}) map[string]interface{} {
	if len(output) == 0 {
		return payload
	}
	steps, ok := payload["steps"].(map[string]interface{})
	if !ok {
		steps = map[string]interface{}{}
		payload["steps"] = steps
	}
	steps[strconv.Itoa(index+1)] = output
	return payload
}

// RenderTemplate substitutes {{path}} with a payload value; unknown paths are
// left empty rather than failing the action.
func RenderTemplate(template string, payload map[string]interface{}) string {
	if !strings.Contains(template, "{{") {
		return template
	}
	var builder strings.Builder
	rest := template
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			builder.WriteString(rest)
			break
		}
		end := strings.Index(rest[start:], "}}")
		if end < 0 {
			builder.WriteString(rest)
			break
		}
		builder.WriteString(rest[:start])
		path := strings.TrimSpace(rest[start+2 : start+end])
		if value, ok := LookupPath(payload, path); ok {
			builder.WriteString(toString(value))
		}
		rest = rest[start+end+2:]
	}
	return builder.String()
}
