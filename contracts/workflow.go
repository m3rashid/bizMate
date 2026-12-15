package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// WorkflowDefinition is the editable setup of a workflow: the live definition,
// a draft, or a published version snapshot. Rich JSON fields (trigger config,
// conditions, actions, graph) are opaque here: the web app refines them with
// its own union types.
type WorkflowDefinition struct {
	TriggerType   string                           `json:"trigger_type"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
	Graph         repository.WorkflowGraph         `json:"graph"`
}

func WorkflowDefinitionFromModel(definition repository.WorkflowDefinition) WorkflowDefinition {
	return WorkflowDefinition{
		TriggerType:   definition.TriggerType,
		TriggerConfig: definition.TriggerConfig,
		Conditions:    definition.Conditions,
		Actions:       definition.Actions,
		Graph:         definition.Graph,
	}
}

// Workflow mirrors the workflow row returned by the workflow endpoints.
type Workflow struct {
	ID                  uuid.UUID                        `json:"id"`
	WorkspaceID         uuid.UUID                        `json:"workspace_id"`
	Name                string                           `json:"name"`
	Description         string                           `json:"description"`
	Enabled             bool                             `json:"enabled"`
	TriggerType         string                           `json:"trigger_type"`
	TriggerConfig       repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions          repository.WorkflowConditionSet  `json:"conditions"`
	Actions             repository.WorkflowActionList    `json:"actions"`
	CreatedByID         uuid.UUID                        `json:"created_by_id"`
	UpdatedByID         *string                          `json:"updated_by_id"`
	RunCount            int32                            `json:"run_count"`
	LastRunAt           *time.Time                       `json:"last_run_at"`
	Deleted             bool                             `json:"deleted"`
	CreatedAt           time.Time                        `json:"created_at"`
	UpdatedAt           time.Time                        `json:"updated_at"`
	LastRunStatus       *string                          `json:"last_run_status"`
	LastRunError        *string                          `json:"last_run_error"`
	Graph               repository.WorkflowGraph         `json:"graph"`
	ConsecutiveFailures int32                            `json:"consecutive_failures"`
	Draft               WorkflowDefinition               `json:"draft"`
}

func WorkflowFromModel(wf repository.Workflow) Workflow {
	return Workflow{
		ID:                  wf.ID,
		WorkspaceID:         wf.WorkspaceID,
		Name:                wf.Name,
		Description:         wf.Description,
		Enabled:             wf.Enabled,
		TriggerType:         wf.TriggerType,
		TriggerConfig:       wf.TriggerConfig,
		Conditions:          wf.Conditions,
		Actions:             wf.Actions,
		CreatedByID:         wf.CreatedByID,
		UpdatedByID:         optionalUUID(wf.UpdatedByID),
		RunCount:            wf.RunCount,
		LastRunAt:           optionalTime(wf.LastRunAt),
		Deleted:             wf.Deleted,
		CreatedAt:           wf.CreatedAt.Time,
		UpdatedAt:           wf.UpdatedAt.Time,
		LastRunStatus:       wf.LastRunStatus,
		LastRunError:        wf.LastRunError,
		Graph:               wf.Graph,
		ConsecutiveFailures: wf.ConsecutiveFailures,
		Draft:               WorkflowDefinitionFromModel(wf.Draft),
	}
}

func WorkflowsFromModels(workflows []repository.Workflow) []Workflow {
	out := make([]Workflow, 0, len(workflows))
	for _, wf := range workflows {
		out = append(out, WorkflowFromModel(wf))
	}
	return out
}

// WorkflowRun is one execution of a workflow.
type WorkflowRun struct {
	ID                uuid.UUID                        `json:"id"`
	WorkflowID        uuid.UUID                        `json:"workflow_id"`
	WorkspaceID       uuid.UUID                        `json:"workspace_id"`
	Status            string                           `json:"status"`
	TriggerType       string                           `json:"trigger_type"`
	TriggerPayload    repository.WorkflowTriggerConfig `json:"trigger_payload"`
	IdempotencyKey    *string                          `json:"idempotency_key"`
	ActionsSnapshot   repository.WorkflowActionList    `json:"actions_snapshot"`
	ActionLog         repository.WorkflowActionLogList `json:"action_log"`
	NextActionIndex   int32                            `json:"next_action_index"`
	ConditionsMatched *bool                            `json:"conditions_matched"`
	Depth             int32                            `json:"depth"`
	RetryOf           *string                          `json:"retry_of"`
	Error             *string                          `json:"error"`
	StartedAt         *time.Time                       `json:"started_at"`
	ResumeAt          *time.Time                       `json:"resume_at"`
	FinishedAt        *time.Time                       `json:"finished_at"`
	CreatedAt         time.Time                        `json:"created_at"`
	ClaimedAt         *time.Time                       `json:"claimed_at"`
	SourceType        *string                          `json:"source_type"`
	SourceID          *string                          `json:"source_id"`
	CancelRequestedAt *time.Time                       `json:"cancel_requested_at"`
	GraphSnapshot     repository.WorkflowGraph         `json:"graph_snapshot"`
	DeadlineAt        time.Time                        `json:"deadline_at"`
	OutcomeRecorded   bool                             `json:"outcome_recorded"`
	RetryAttempt      int32                            `json:"retry_attempt"`
}

func WorkflowRunFromModel(run repository.WorkflowRun) WorkflowRun {
	return WorkflowRun{
		ID:                run.ID,
		WorkflowID:        run.WorkflowID,
		WorkspaceID:       run.WorkspaceID,
		Status:            run.Status,
		TriggerType:       run.TriggerType,
		TriggerPayload:    run.TriggerPayload,
		IdempotencyKey:    run.IdempotencyKey,
		ActionsSnapshot:   run.ActionsSnapshot,
		ActionLog:         run.ActionLog,
		NextActionIndex:   run.NextActionIndex,
		ConditionsMatched: run.ConditionsMatched,
		Depth:             run.Depth,
		RetryOf:           optionalUUID(run.RetryOf),
		Error:             run.Error,
		StartedAt:         optionalTime(run.StartedAt),
		ResumeAt:          optionalTime(run.ResumeAt),
		FinishedAt:        optionalTime(run.FinishedAt),
		CreatedAt:         run.CreatedAt.Time,
		ClaimedAt:         optionalTime(run.ClaimedAt),
		SourceType:        run.SourceType,
		SourceID:          run.SourceID,
		CancelRequestedAt: optionalTime(run.CancelRequestedAt),
		GraphSnapshot:     run.GraphSnapshot,
		DeadlineAt:        run.DeadlineAt.Time,
		OutcomeRecorded:   run.OutcomeRecorded,
		RetryAttempt:      run.RetryAttempt,
	}
}

// WorkflowRunListItem is one row of the run list: the run plus the workflow
// name the list query joins in.
type WorkflowRunListItem struct {
	ID                uuid.UUID                        `json:"id"`
	WorkflowID        uuid.UUID                        `json:"workflow_id"`
	WorkspaceID       uuid.UUID                        `json:"workspace_id"`
	Status            string                           `json:"status"`
	TriggerType       string                           `json:"trigger_type"`
	TriggerPayload    repository.WorkflowTriggerConfig `json:"trigger_payload"`
	IdempotencyKey    *string                          `json:"idempotency_key"`
	ActionsSnapshot   repository.WorkflowActionList    `json:"actions_snapshot"`
	ActionLog         repository.WorkflowActionLogList `json:"action_log"`
	NextActionIndex   int32                            `json:"next_action_index"`
	ConditionsMatched *bool                            `json:"conditions_matched"`
	Depth             int32                            `json:"depth"`
	RetryOf           *string                          `json:"retry_of"`
	Error             *string                          `json:"error"`
	StartedAt         *time.Time                       `json:"started_at"`
	ResumeAt          *time.Time                       `json:"resume_at"`
	FinishedAt        *time.Time                       `json:"finished_at"`
	CreatedAt         time.Time                        `json:"created_at"`
	ClaimedAt         *time.Time                       `json:"claimed_at"`
	SourceType        *string                          `json:"source_type"`
	SourceID          *string                          `json:"source_id"`
	CancelRequestedAt *time.Time                       `json:"cancel_requested_at"`
	GraphSnapshot     repository.WorkflowGraph         `json:"graph_snapshot"`
	DeadlineAt        time.Time                        `json:"deadline_at"`
	OutcomeRecorded   bool                             `json:"outcome_recorded"`
	RetryAttempt      int32                            `json:"retry_attempt"`
	WorkflowName      string                           `json:"workflow_name"`
}

func WorkflowRunListItemFromRow(row repository.ListWorkflowRunsRow) WorkflowRunListItem {
	return WorkflowRunListItem{
		ID:                row.ID,
		WorkflowID:        row.WorkflowID,
		WorkspaceID:       row.WorkspaceID,
		Status:            row.Status,
		TriggerType:       row.TriggerType,
		TriggerPayload:    row.TriggerPayload,
		IdempotencyKey:    row.IdempotencyKey,
		ActionsSnapshot:   row.ActionsSnapshot,
		ActionLog:         row.ActionLog,
		NextActionIndex:   row.NextActionIndex,
		ConditionsMatched: row.ConditionsMatched,
		Depth:             row.Depth,
		RetryOf:           optionalUUID(row.RetryOf),
		Error:             row.Error,
		StartedAt:         optionalTime(row.StartedAt),
		ResumeAt:          optionalTime(row.ResumeAt),
		FinishedAt:        optionalTime(row.FinishedAt),
		CreatedAt:         row.CreatedAt.Time,
		ClaimedAt:         optionalTime(row.ClaimedAt),
		SourceType:        row.SourceType,
		SourceID:          row.SourceID,
		CancelRequestedAt: optionalTime(row.CancelRequestedAt),
		GraphSnapshot:     row.GraphSnapshot,
		DeadlineAt:        row.DeadlineAt.Time,
		OutcomeRecorded:   row.OutcomeRecorded,
		RetryAttempt:      row.RetryAttempt,
		WorkflowName:      row.WorkflowName,
	}
}

func WorkflowRunListItemsFromRows(rows []repository.ListWorkflowRunsRow) []WorkflowRunListItem {
	out := make([]WorkflowRunListItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, WorkflowRunListItemFromRow(row))
	}
	return out
}

// WorkflowRunNode is one node of a graph run.
type WorkflowRunNode struct {
	RunID      uuid.UUID                        `json:"run_id"`
	NodeID     string                           `json:"node_id"`
	Status     string                           `json:"status"`
	Attempt    int32                            `json:"attempt"`
	Output     repository.WorkflowTriggerConfig `json:"output"`
	Error      *string                          `json:"error"`
	StartedAt  *time.Time                       `json:"started_at"`
	FinishedAt *time.Time                       `json:"finished_at"`
	ResumeAt   *time.Time                       `json:"resume_at"`
}

func WorkflowRunNodeFromModel(node repository.WorkflowRunNode) WorkflowRunNode {
	return WorkflowRunNode{
		RunID:      node.RunID,
		NodeID:     node.NodeID,
		Status:     node.Status,
		Attempt:    node.Attempt,
		Output:     node.Output,
		Error:      node.Error,
		StartedAt:  optionalTime(node.StartedAt),
		FinishedAt: optionalTime(node.FinishedAt),
		ResumeAt:   optionalTime(node.ResumeAt),
	}
}

func WorkflowRunNodesFromModels(nodes []repository.WorkflowRunNode) []WorkflowRunNode {
	out := make([]WorkflowRunNode, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, WorkflowRunNodeFromModel(node))
	}
	return out
}

// WorkflowVersion is one published snapshot of a workflow definition.
type WorkflowVersion struct {
	ID          uuid.UUID          `json:"id"`
	WorkflowID  uuid.UUID          `json:"workflow_id"`
	WorkspaceID uuid.UUID          `json:"workspace_id"`
	Definition  WorkflowDefinition `json:"definition"`
	CreatedByID uuid.UUID          `json:"created_by_id"`
	CreatedAt   time.Time          `json:"created_at"`
}

func WorkflowVersionFromModel(version repository.WorkflowVersion) WorkflowVersion {
	return WorkflowVersion{
		ID:          version.ID,
		WorkflowID:  version.WorkflowID,
		WorkspaceID: version.WorkspaceID,
		Definition:  WorkflowDefinitionFromModel(version.Definition),
		CreatedByID: version.CreatedByID,
		CreatedAt:   version.CreatedAt.Time,
	}
}

func WorkflowVersionsFromModels(versions []repository.WorkflowVersion) []WorkflowVersion {
	out := make([]WorkflowVersion, 0, len(versions))
	for _, version := range versions {
		out = append(out, WorkflowVersionFromModel(version))
	}
	return out
}

// WorkflowTemplate is a ready-made workflow recipe offered in the builder.
type WorkflowTemplate struct {
	ID            string                           `json:"id"`
	Name          string                           `json:"name"`
	Description   string                           `json:"description"`
	Category      string                           `json:"category"`
	TriggerType   string                           `json:"trigger_type"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
}

// WorkflowMeta lists the trigger types, action types and condition operators
// the builder can offer.
type WorkflowMeta struct {
	Triggers  []string `json:"triggers"`
	Actions   []string `json:"actions"`
	Operators []string `json:"operators"`
}

// WorkflowFailureReason is one grouped run error with its occurrence count.
type WorkflowFailureReason struct {
	Error    string `json:"error"`
	Failures int64  `json:"failures"`
}

// WorkflowAnalytics is the run summary of one workflow.
type WorkflowAnalytics struct {
	WorkflowID uuid.UUID               `json:"workflow_id"`
	TotalRuns  int64                   `json:"total_runs"`
	Succeeded  int64                   `json:"succeeded"`
	Failed     int64                   `json:"failed"`
	Canceled   int64                   `json:"canceled"`
	AvgSeconds float64                 `json:"avg_seconds"`
	TopErrors  []WorkflowFailureReason `json:"top_errors"`
}

// WorkflowTestAction is one action of a dry run: what would run and whether it
// would fire.
type WorkflowTestAction struct {
	Type   string                 `json:"type"`
	Status string                 `json:"status"`
	Config map[string]interface{} `json:"config,omitempty"`
	Note   string                 `json:"note,omitempty"`
}

// WorkflowTestConditionCheck explains one condition that did not match: what
// was compared and what the payload actually held.
type WorkflowTestConditionCheck struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Expected interface{} `json:"expected"`
	Actual   interface{} `json:"actual"`
	Exists   bool        `json:"exists"`
}

// WorkflowTestResult is what the builder shows for a dry run.
type WorkflowTestResult struct {
	ConditionsMatched bool                         `json:"conditions_matched"`
	FailedConditions  []WorkflowTestConditionCheck `json:"failed_conditions"`
	Actions           []WorkflowTestAction         `json:"actions"`
}

// SaveWorkflowReqBody is the create/update workflow request.
type SaveWorkflowReqBody struct {
	ID            uuid.UUID                        `json:"id"`
	Name          string                           `json:"name" validate:"required"`
	Description   string                           `json:"description"`
	Enabled       bool                             `json:"enabled"`
	TriggerType   string                           `json:"trigger_type" validate:"required"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
	Graph         repository.WorkflowGraph         `json:"graph"`
}

// TestWorkflowReqBody dry-runs a workflow definition.
type TestWorkflowReqBody struct {
	TriggerType    string                           `json:"trigger_type"`
	TriggerConfig  repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions     repository.WorkflowConditionSet  `json:"conditions"`
	Actions        repository.WorkflowActionList    `json:"actions"`
	Graph          repository.WorkflowGraph         `json:"graph"`
	TriggerPayload repository.WorkflowTriggerConfig `json:"trigger_payload"`
}

// WorkflowDefinitionReqBody is an unpublished workflow definition.
type WorkflowDefinitionReqBody struct {
	TriggerType   string                           `json:"trigger_type"`
	TriggerConfig repository.WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    repository.WorkflowConditionSet  `json:"conditions"`
	Actions       repository.WorkflowActionList    `json:"actions"`
	Graph         repository.WorkflowGraph         `json:"graph"`
}

// CreateFromTemplateReqBody optionally names a workflow created from a template.
type CreateFromTemplateReqBody struct {
	Name string `json:"name"`
}
