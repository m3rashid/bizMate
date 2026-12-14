package workflow

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bizMate/repository"
)

// Trigger types. Every core object emits one of these; schedule and manual
// are started by the worker and the run endpoint instead of a request.
const (
	TriggerFormResponse   = "form_response"
	TriggerTask           = "task"
	TriggerCalendarEvent  = "calendar_event"
	TriggerUserJoined     = "user_joined"
	TriggerInviteAccepted = "invite_accepted"
	TriggerSchedule       = "schedule"
	TriggerManual         = "manual"
)

var TriggerTypes = []string{
	TriggerFormResponse,
	TriggerTask,
	TriggerCalendarEvent,
	TriggerUserJoined,
	TriggerInviteAccepted,
	TriggerSchedule,
	TriggerManual,
}

// Action types.
const (
	ActionNotify           = "notify"
	ActionCreateTask       = "create_task"
	ActionCreateEvent      = "create_event"
	ActionAssignRole       = "assign_role"
	ActionAssignPermission = "assign_permission"
	ActionWebhook          = "webhook"
	ActionDelay            = "delay"
	ActionBranch           = "branch"
	ActionStop             = "stop"
)

var ActionTypes = []string{
	ActionNotify,
	ActionCreateTask,
	ActionCreateEvent,
	ActionAssignRole,
	ActionAssignPermission,
	ActionWebhook,
	ActionDelay,
	ActionBranch,
	ActionStop,
}

// Run statuses.
const (
	RunStatusQueued   = "queued"
	RunStatusRunning  = "running"
	RunStatusWaiting  = "waiting"
	RunStatusSuccess  = "success"
	RunStatusFailed   = "failed"
	RunStatusSkipped  = "skipped"
	RunStatusCanceled = "canceled"
)

const (
	maxDepth          = 5
	maxRunsPerMinute  = 30
	maxActionsPerRun  = 50
	maxWebhookTimeout = 10
)

// Source identifies the object that fired a trigger, so a run links back to
// the form response, task, event or invite it came from.
type Source struct {
	Type string
	ID   string
}

func IsValidTrigger(trigger string) bool {
	for _, t := range TriggerTypes {
		if t == trigger {
			return true
		}
	}
	return false
}

func IsValidAction(action string) bool {
	for _, a := range ActionTypes {
		if a == action {
			return true
		}
	}
	return false
}

// ValidateWorkflow rejects definitions the engine cannot execute, so a broken
// workflow never reaches a trigger.
func ValidateWorkflow(triggerType string, triggerConfig repository.WorkflowTriggerConfig, conditions repository.WorkflowConditionSet, actions repository.WorkflowActionList) error {
	if !IsValidTrigger(triggerType) {
		return fmt.Errorf("unknown trigger %q", triggerType)
	}
	if triggerType == TriggerSchedule {
		if err := validateScheduleConfig(triggerConfig); err != nil {
			return err
		}
	}
	if err := validateConditions(conditions); err != nil {
		return err
	}
	if len(actions) == 0 {
		return fmt.Errorf("a workflow needs at least one action")
	}
	return validateActions(actions, 1)
}

func validateScheduleConfig(config repository.WorkflowTriggerConfig) error {
	mode := configString(config, "mode")
	switch mode {
	case "", "interval", "daily", "weekly":
	default:
		return fmt.Errorf("unknown schedule mode %q", mode)
	}
	if mode == "" || mode == "interval" {
		return nil
	}
	if raw := configString(config, "time"); raw != "" {
		if _, err := time.Parse("15:04", raw); err != nil {
			return fmt.Errorf("schedule time must be HH:MM")
		}
	}
	if tz := configString(config, "timezone"); tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return fmt.Errorf("unknown timezone %q", tz)
		}
	}
	if mode == "weekly" {
		if weekday := configInt(config, "weekday", 1); weekday < 1 || weekday > 7 {
			return fmt.Errorf("weekday must be between 1 and 7")
		}
	}
	return nil
}

func validateActions(actions repository.WorkflowActionList, depth int) error {
	if depth > maxActionsPerRun {
		return fmt.Errorf("workflow is nested too deeply")
	}
	for _, action := range actions {
		if !IsValidAction(action.Type) {
			return fmt.Errorf("unknown action %q", action.Type)
		}
		switch action.Type {
		case ActionDelay:
			if configInt(action.Config, "minutes", 0) <= 0 {
				return fmt.Errorf("delay needs minutes greater than 0")
			}
		case ActionBranch:
			condition, err := configConditionSet(action.Config, "condition")
			if err != nil {
				return err
			}
			if err := validateConditions(condition); err != nil {
				return err
			}
			if err := validateActions(configActions(action.Config, "then"), depth+1); err != nil {
				return err
			}
			if err := validateActions(configActions(action.Config, "else"), depth+1); err != nil {
				return err
			}
		case ActionWebhook:
			url := configString(action.Config, "url")
			if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
				return fmt.Errorf("webhook url must start with http:// or https://")
			}
		case ActionCreateEvent:
			startRaw := configString(action.Config, "start_time")
			if strings.TrimSpace(startRaw) == "" {
				return fmt.Errorf("create_event needs a start_time")
			}
			if tz := configString(action.Config, "timezone"); tz != "" {
				if _, err := time.LoadLocation(tz); err != nil {
					return fmt.Errorf("unknown timezone %q", tz)
				}
			}
			// a template can only be checked once the run renders it
			if !strings.Contains(startRaw, "{{") {
				if _, err := parseEventStart(startRaw, eventLocation(action.Config)); err != nil {
					return fmt.Errorf("start_time: %w", err)
				}
			}
		}
	}
	return nil
}

func validateConditions(set repository.WorkflowConditionSet) error {
	if set.Match != "" && set.Match != "all" && set.Match != "any" {
		return fmt.Errorf("condition match must be all or any")
	}
	for _, group := range set.Groups {
		if group.Match != "" && group.Match != "all" && group.Match != "any" {
			return fmt.Errorf("condition group match must be all or any")
		}
		for _, condition := range group.Conditions {
			if strings.TrimSpace(condition.Field) == "" {
				return fmt.Errorf("condition field is required")
			}
			if !repository.IsValidConditionOperator(condition.Operator) {
				return fmt.Errorf("unknown condition operator %q", condition.Operator)
			}
		}
	}
	return nil
}

func configString(config map[string]interface{}, key string) string {
	value, ok := config[key]
	if !ok || value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", value)
}

func configInt(config map[string]interface{}, key string, fallback int) int {
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	}
	return fallback
}

func configBool(config map[string]interface{}, key string, fallback bool) bool {
	value, ok := config[key]
	if !ok || value == nil {
		return fallback
	}
	if b, ok := value.(bool); ok {
		return b
	}
	return fallback
}

func configStrings(config map[string]interface{}, key string) []string {
	value, ok := config[key]
	if !ok || value == nil {
		return nil
	}
	out := []string{}
	switch v := value.(type) {
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	case string:
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// configActions converts a JSON array from an action config into typed actions.
func configActions(config map[string]interface{}, key string) repository.WorkflowActionList {
	value, ok := config[key]
	if !ok || value == nil {
		return repository.WorkflowActionList{}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return repository.WorkflowActionList{}
	}
	var actions repository.WorkflowActionList
	if err := json.Unmarshal(raw, &actions); err != nil {
		return repository.WorkflowActionList{}
	}
	return actions
}

func configConditionSet(config map[string]interface{}, key string) (repository.WorkflowConditionSet, error) {
	value, ok := config[key]
	if !ok || value == nil {
		return repository.WorkflowConditionSet{}, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return repository.WorkflowConditionSet{}, err
	}
	var set repository.WorkflowConditionSet
	if err := json.Unmarshal(raw, &set); err != nil {
		return repository.WorkflowConditionSet{}, err
	}
	return set, nil
}
