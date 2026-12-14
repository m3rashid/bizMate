package workflow

import (
	jobqueue "bizMate/queue"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	permissionservice "bizMate/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Command asks the API to perform one domain write on behalf of a run. The
// worker owns the run ledger; the API owns tasks, calendar, roles, permissions
// and notifications.
type Command struct {
	CommandID   string `json:"command_id"`
	RunID       string `json:"run_id"`
	WorkspaceID string `json:"workspace_id"`
	ActionIndex int32  `json:"action_index"`
	NodeID      string `json:"node_id,omitempty"`
	Type        string `json:"type"`
}

const (
	commandPollInterval = 500 * time.Millisecond
	commandTimeout      = 2 * time.Minute
)

var errCommandTimeout = errors.New("timed out waiting for the action to be applied")

// isCommandAction reports whether an action writes domain state and must go
// through the API. Webhook is a side effect but stays in the worker, which is
// the only process allowed to make it.
func isCommandAction(actionType string) bool {
	switch actionType {
	case ActionNotify, ActionCreateTask, ActionCreateEvent, ActionAssignRole, ActionAssignPermission:
		return true
	}
	return false
}

func commandIDFor(runID uuid.UUID, actionIndex int32) string {
	return runID.String() + ":" + strconv.Itoa(int(actionIndex))
}

// runCommand executes a domain write: it records the command, hands it to the
// API and waits for the result. With no command queue configured it falls back
// to executing inline, which keeps single-process dev working.
func (r *runContext) runCommand(action repository.WorkflowAction) (map[string]interface{}, error) {
	if commandQueue == nil {
		return r.perform(action)
	}

	commandID := commandIDFor(r.run.ID, r.index)
	var nodeID *string
	if r.nodeID != "" {
		commandID = r.run.ID.String() + ":" + r.nodeID
		nodeID = &r.nodeID
	}
	if _, err := r.queries.CreateWorkflowCommand(r.ctx, repository.CreateWorkflowCommandParams{
		CommandID:   commandID,
		RunID:       r.run.ID,
		WorkspaceID: r.run.WorkspaceID,
		ActionIndex: r.index,
		Type:        action.Type,
		NodeID:      nodeID,
	}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	body, err := json.Marshal(Command{
		CommandID:   commandID,
		RunID:       r.run.ID.String(),
		WorkspaceID: r.run.WorkspaceID.String(),
		ActionIndex: r.index,
		NodeID:      r.nodeID,
		Type:        action.Type,
	})
	if err != nil {
		return nil, err
	}
	if err := retry(r.ctx, maxActionAttempts, func() error { return commandQueue.Send(r.ctx, body) }); err != nil {
		return nil, fmt.Errorf("could not queue the action: %w", err)
	}
	return r.awaitCommand(commandID)
}

func (r *runContext) awaitCommand(commandID string) (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(r.ctx, commandTimeout)
	defer cancel()
	ticker := time.NewTicker(commandPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, errCommandTimeout
		case <-ticker.C:
			command, err := r.queries.GetWorkflowCommand(ctx, commandID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				return nil, err
			}
			switch command.Status {
			case "success":
				if command.Output == nil {
					return map[string]interface{}{}, nil
				}
				return command.Output, nil
			case "failed", "canceled":
				msg := command.Status
				if command.Error != nil {
					msg = *command.Error
				}
				return nil, errors.New(msg)
			}
		}
	}
}

// ConsumeCommands is the API side of the split: it applies domain writes
// requested by workers. Run it in the API process only.
func ConsumeCommands(ctx context.Context, queue jobqueue.Queue) {
	for ctx.Err() == nil {
		messages, err := queue.Receive(ctx, 10)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			sleepContext(ctx, time.Second)
			continue
		}
		for _, message := range messages {
			command := Command{}
			if err := json.Unmarshal(message.Body, &command); err != nil || command.CommandID == "" {
				_ = queue.Delete(ctx, message.ReceiptHandle)
				continue
			}
			ApplyCommand(ctx, command)
			_ = queue.Delete(ctx, message.ReceiptHandle)
		}
	}
}

// ApplyCommand applies one command exactly once: the command row is locked,
// the domain write and the completion commit in one transaction, and a
// duplicate delivery sees a non-pending row and does nothing.
func ApplyCommand(ctx context.Context, command Command) {
	runID, runErr := uuid.Parse(command.RunID)
	workspaceID, wsErr := uuid.Parse(command.WorkspaceID)
	if runErr != nil || wsErr != nil {
		return
	}
	pool, err := utils.GetPostgresDB()
	if err != nil {
		return
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	queries := repository.New(pool).WithTx(tx)

	stored, err := queries.GetWorkflowCommandForUpdate(ctx, command.CommandID)
	if err != nil || stored.Status != "pending" {
		return
	}

	complete := func(status string, output repository.WorkflowTriggerConfig, applyErr *string) bool {
		if err := queries.CompleteWorkflowCommand(ctx, repository.CompleteWorkflowCommandParams{
			CommandID: command.CommandID,
			Status:    status,
			Output:    output,
			Error:     applyErr,
		}); err != nil {
			return false
		}
		return tx.Commit(ctx) == nil
	}
	fail := func(message string) {
		complete("failed", nil, &message)
	}

	run, err := queries.GetWorkflowRunById(ctx, repository.GetWorkflowRunByIdParams{ID: runID, WorkspaceID: workspaceID})
	if err != nil {
		fail("run not found")
		return
	}
	if run.Status != RunStatusRunning {
		complete("canceled", nil, nil)
		return
	}
	if run.CancelRequestedAt.Valid {
		complete("canceled", nil, nil)
		return
	}
	wf, err := queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: run.WorkflowID, WorkspaceID: run.WorkspaceID})
	if err != nil {
		fail("workflow no longer exists")
		return
	}
	if int(command.ActionIndex) >= len(run.ActionsSnapshot) && command.NodeID == "" {
		fail("action no longer exists in the run snapshot")
		return
	}
	action := repository.WorkflowAction{}
	if command.NodeID != "" {
		node, ok := run.GraphSnapshot.Node(command.NodeID)
		if !ok {
			fail("node no longer exists in the run snapshot")
			return
		}
		action = repository.WorkflowAction{Type: node.Type, Config: node.Config}
	} else {
		action = run.ActionsSnapshot[command.ActionIndex]
	}
	if action.Type != command.Type || !isCommandAction(action.Type) {
		fail("command does not match the run action")
		return
	}
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{UserID: wf.CreatedByID, WorkspaceID: wf.WorkspaceID})
	if err != nil || !member {
		fail("workflow owner is no longer a member of this workspace")
		return
	}
	held, err := permissionservice.GetUserPermissions(ctx, wf.CreatedByID, wf.WorkspaceID)
	if err != nil {
		fail("could not load the workflow owner's permissions")
		return
	}

	runner := &runContext{
		ctx:      ctx,
		queries:  queries,
		workflow: wf,
		run:      run,
		payload:  run.TriggerPayload,
		actions:  run.ActionsSnapshot,
		log:      run.ActionLog,
		index:    command.ActionIndex,
		nodeID:   command.NodeID,
		held:     held,
	}
	if !run.GraphSnapshot.IsEmpty() {
		runner.payload = buildGraphContext(ctx, queries, run)
	} else {
		for _, entry := range run.ActionLog {
			runner.payload = withStepResult(runner.payload, entry.Index, entry.Output)
		}
	}

	output, err := runner.perform(action)
	if err != nil {
		fail(err.Error())
		return
	}
	if complete("success", repository.WorkflowTriggerConfig(output), nil) {
		emitChainedTrigger(ctx, wf, run, action, output)
	}
}

// emitChainedTrigger re-enters the trigger pipeline after a workflow-caused
// write, so automation-created objects can start other workflows. depth bounds
// the chain; the per-workflow rate limit bounds the rest.
func emitChainedTrigger(ctx context.Context, wf repository.Workflow, run repository.WorkflowRun, action repository.WorkflowAction, output map[string]interface{}) {
	switch action.Type {
	case ActionCreateTask:
		taskID := toString(output["task_id"])
		if taskID == "" {
			return
		}
		dispatch(ctx, wf.WorkspaceID, TriggerTask, Source{Type: TriggerTask, ID: taskID}, repository.WorkflowTriggerConfig{
			"event":        "created",
			"task_id":      taskID,
			"title":        toString(output["title"]),
			"workspace_id": wf.WorkspaceID.String(),
		}, "task_created:"+taskID, run.Depth+1)
	case ActionCreateEvent:
		eventID := toString(output["event_id"])
		if eventID == "" {
			return
		}
		dispatch(ctx, wf.WorkspaceID, TriggerCalendarEvent, Source{Type: TriggerCalendarEvent, ID: eventID}, repository.WorkflowTriggerConfig{
			"event":        "created",
			"event_id":     eventID,
			"name":         toString(output["name"]),
			"start_time":   toString(output["start_time"]),
			"workspace_id": wf.WorkspaceID.String(),
		}, "calendar_event_created:"+eventID, run.Depth+1)
	}
}
