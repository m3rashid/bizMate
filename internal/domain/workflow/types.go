package workflow

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"bizMate/internal/domain/model"
)

// Every core object emits one of these; schedule and manual come from the worker and run endpoint, not a request.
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

// Source identifies the object that fired a trigger, so a run links back to its form response, task, event or invite.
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

// ValidateWorkflow rejects definitions the engine cannot execute, so a broken workflow never reaches a trigger.
func ValidateWorkflow(triggerType string, triggerConfig model.WorkflowTriggerConfig, conditions model.WorkflowConditionSet, actions model.WorkflowActionList) error {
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

// NormalizeDefinition fills the defaults the HTTP form and the agent tool both rely on.
func NormalizeDefinition(triggerConfig *model.WorkflowTriggerConfig, conditions *model.WorkflowConditionSet) {
	if conditions.Match == "" {
		conditions.Match = "all"
	}
	if conditions.Groups == nil {
		conditions.Groups = []model.WorkflowConditionGroup{}
	}
	if *triggerConfig == nil {
		*triggerConfig = model.WorkflowTriggerConfig{}
	}
	for i := range conditions.Groups {
		if conditions.Groups[i].Match == "" {
			conditions.Groups[i].Match = "all"
		}
	}
}

// ValidateDefinition checks a saved workflow: a name, and either actions or a graph.
func ValidateDefinition(name, triggerType string, triggerConfig model.WorkflowTriggerConfig, conditions model.WorkflowConditionSet, actions model.WorkflowActionList, graph model.WorkflowGraph) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("name is required")
	}
	if !graph.IsEmpty() {
		if len(actions) > 0 {
			return fmt.Errorf("a workflow uses actions or a graph, not both")
		}
		return ValidateGraphWorkflow(triggerType, triggerConfig, conditions, graph)
	}
	return ValidateWorkflow(triggerType, triggerConfig, conditions, actions)
}

func validateScheduleConfig(config model.WorkflowTriggerConfig) error {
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

func validateActions(actions model.WorkflowActionList, depth int) error {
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

func validateConditions(set model.WorkflowConditionSet) error {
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
			if !model.IsValidConditionOperator(condition.Operator) {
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

func configActions(config map[string]interface{}, key string) model.WorkflowActionList {
	value, ok := config[key]
	if !ok || value == nil {
		return model.WorkflowActionList{}
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return model.WorkflowActionList{}
	}
	var actions model.WorkflowActionList
	if err := json.Unmarshal(raw, &actions); err != nil {
		return model.WorkflowActionList{}
	}
	return actions
}

func configConditionSet(config map[string]interface{}, key string) (model.WorkflowConditionSet, error) {
	value, ok := config[key]
	if !ok || value == nil {
		return model.WorkflowConditionSet{}, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return model.WorkflowConditionSet{}, err
	}
	var set model.WorkflowConditionSet
	if err := json.Unmarshal(raw, &set); err != nil {
		return model.WorkflowConditionSet{}, err
	}
	return set, nil
}
