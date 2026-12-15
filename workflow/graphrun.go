package workflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	permissionservice "bizMate/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Graph runs execute one node per queue message. workflow_run_nodes is the
// ledger: the claim is per node, so branches can run in parallel and a crash
// only replays the node that was in flight.

// executeGraphInline drives a graph run without SQS, for single-process dev and
// tests. The queue is in-memory; the node handlers are the same ones the worker
// uses.
func executeGraphInline(ctx context.Context, queries *repository.Queries, wf repository.Workflow, run repository.WorkflowRun) {
	queue := utils.NewMemoryQueue()
	startGraphRun(ctx, queries, queue, run)

	// a resumed run may already have queued or due nodes without messages
	nodes, _ := queries.ListWorkflowRunNodes(ctx, run.ID)
	for _, node := range nodes {
		if node.Status == "waiting" {
			queued, err := queries.QueueWaitingWorkflowRunNode(ctx, repository.QueueWaitingWorkflowRunNodeParams{RunID: run.ID, NodeID: node.NodeID})
			if err != nil {
				continue
			}
			_ = queue.Send(ctx, encodeJob(Job{RunID: run.ID.String(), WorkspaceID: run.WorkspaceID.String(), NodeID: queued.NodeID}))
			continue
		}
		if node.Status == "queued" {
			_ = queue.Send(ctx, encodeJob(Job{RunID: run.ID.String(), WorkspaceID: run.WorkspaceID.String(), NodeID: node.NodeID}))
		}
	}

	for {
		messages, _ := queue.Receive(ctx, 10)
		if len(messages) == 0 {
			return
		}
		for _, message := range messages {
			job, ok := decodeJob(message.Body)
			if !ok {
				continue
			}
			handleNodeMessage(ctx, queries, queue, message, job, WorkerOptions{})
		}
	}
}

// startGraphRun prepares the node rows and queues the roots. Called once when
// the run-level message is claimed.
func startGraphRun(ctx context.Context, queries *repository.Queries, queue utils.Queue, run repository.WorkflowRun) {
	graph := run.GraphSnapshot
	for _, node := range graph.Nodes {
		_ = queries.CreateWorkflowRunNode(ctx, repository.CreateWorkflowRunNodeParams{RunID: run.ID, NodeID: node.ID})
	}
	for _, root := range graph.Roots() {
		queueNode(ctx, queries, queue, run, root)
	}
	refreshRunStatus(ctx, queries, run.ID, run.WorkspaceID)
}

func queueNode(ctx context.Context, queries *repository.Queries, queue utils.Queue, run repository.WorkflowRun, nodeID string) {
	queued, err := queries.QueueWorkflowRunNode(ctx, repository.QueueWorkflowRunNodeParams{RunID: run.ID, NodeID: nodeID})
	if err != nil {
		return // already queued or finished
	}
	if err := queue.Send(ctx, encodeJob(Job{
		RunID:       run.ID.String(),
		WorkspaceID: run.WorkspaceID.String(),
		NodeID:      queued.NodeID,
	})); err != nil {
		// without its message the node would sit queued forever
		_ = queries.RevertQueuedWorkflowRunNode(ctx, repository.RevertQueuedWorkflowRunNodeParams{RunID: run.ID, NodeID: queued.NodeID})
		logWarning("workflow_enqueue_failed", "", run.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "node_id": queued.NodeID})
	}
}

// handleNodeMessage claims and executes one graph node.
func handleNodeMessage(ctx context.Context, queries *repository.Queries, queue utils.Queue, message utils.QueueMessage, job Job, opts WorkerOptions) {
	runID, err := uuid.Parse(job.RunID)
	workspaceID, wsErr := uuid.Parse(job.WorkspaceID)
	if err != nil || wsErr != nil || job.NodeID == "" {
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	run, err := queries.GetWorkflowRunById(ctx, repository.GetWorkflowRunByIdParams{ID: runID, WorkspaceID: workspaceID})
	if err != nil {
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}
	if isTerminalRunStatus(run.Status) || run.CancelRequestedAt.Valid {
		_ = queries.CancelWorkflowRunNodes(ctx, run.ID)
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}
	if run.DeadlineAt.Valid && now().After(run.DeadlineAt.Time) {
		msg := "run exceeded its maximum lifetime"
		_ = queries.CancelWorkflowRunNodes(ctx, run.ID)
		setRunStatus(ctx, queries, run.ID, run.WorkspaceID, RunStatusFailed, &msg)
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	node, err := queries.ClaimWorkflowRunNode(ctx, repository.ClaimWorkflowRunNodeParams{RunID: runID, NodeID: job.NodeID})
	if err != nil {
		// duplicate delivery or the node already finished
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	wf, err := queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: run.WorkflowID, WorkspaceID: run.WorkspaceID})
	if err != nil {
		finishNodeFailed(ctx, queries, queue, run, node.NodeID, "workflow no longer exists")
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}
	definition, ok := run.GraphSnapshot.Node(node.NodeID)
	if !ok {
		finishNodeFailed(ctx, queries, queue, run, node.NodeID, "node no longer exists in the run snapshot")
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	held, err := loadHeldPermissions(ctx, queries, wf)
	if err != nil {
		finishNodeFailed(ctx, queries, queue, run, node.NodeID, err.Error())
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	runner := &runContext{
		ctx:      ctx,
		queries:  queries,
		workflow: wf,
		run:      run,
		payload:  run.TriggerPayload,
		index:    0,
		nodeID:   node.NodeID,
		held:     held,
	}
	runner.payload = buildGraphContext(ctx, queries, run)

	// a delay only parks the node; the scheduler wakes it
	if definition.Type == ActionDelay {
		minutes := configInt(definition.Config, "minutes", 0)
		_ = queries.WaitWorkflowRunNode(ctx, repository.WaitWorkflowRunNodeParams{
			RunID:    run.ID,
			NodeID:   node.NodeID,
			ResumeAt: pgtype.Timestamptz{Time: now().Add(time.Duration(minutes) * time.Minute), Valid: true},
		})
		refreshRunStatus(ctx, queries, run.ID, run.WorkspaceID)
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	if definition.Type == ActionStop {
		_ = queries.FinishWorkflowRunNode(ctx, repository.FinishWorkflowRunNodeParams{RunID: run.ID, NodeID: node.NodeID, Status: "success"})
		_ = queries.CancelWorkflowRunNodes(ctx, run.ID)
		setRunStatus(ctx, queries, run.ID, run.WorkspaceID, RunStatusSuccess, nil)
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	action := repository.WorkflowAction{Type: definition.Type, Config: definition.Config}
	output, err := runner.perform(action)
	if err != nil {
		// transient failures park the node with a backoff; the scheduler resumes it
		if isRetryableAction(action.Type, err) && node.Attempt < maxActionAttempts {
			_ = queries.WaitWorkflowRunNode(ctx, repository.WaitWorkflowRunNodeParams{
				RunID:    run.ID,
				NodeID:   node.NodeID,
				ResumeAt: pgtype.Timestamptz{Time: now().Add(retryBackoff(node.Attempt)), Valid: true},
			})
			refreshRunStatus(ctx, queries, run.ID, run.WorkspaceID)
			_ = queue.Delete(ctx, message.ReceiptHandle)
			return
		}
		finishNodeFailed(ctx, queries, queue, run, node.NodeID, err.Error())
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	_ = queries.FinishWorkflowRunNode(ctx, repository.FinishWorkflowRunNodeParams{
		RunID:  run.ID,
		NodeID: node.NodeID,
		Status: "success",
		Output: repository.WorkflowTriggerConfig(output),
	})
	runner.payload = withNamedStepResult(runner.payload, node.NodeID, output)
	emitChainedTrigger(ctx, runner.workflow, run, action, output)
	scheduleSuccessors(ctx, queries, queue, run, node.NodeID, runner.payload)
	refreshRunStatus(ctx, queries, run.ID, run.WorkspaceID)
	_ = queue.Delete(ctx, message.ReceiptHandle)
}

// buildGraphContext exposes every finished node's output as
// steps.<node_id>.<key>, so templates and edge conditions see earlier results.
func buildGraphContext(ctx context.Context, queries *repository.Queries, run repository.WorkflowRun) map[string]interface{} {
	payload := run.TriggerPayload
	nodes, err := queries.ListWorkflowRunNodes(ctx, run.ID)
	if err != nil {
		return payload
	}
	for _, node := range nodes {
		payload = withNamedStepResult(payload, node.NodeID, node.Output)
	}
	return payload
}

func withNamedStepResult(payload map[string]interface{}, nodeID string, output map[string]interface{}) map[string]interface{} {
	if len(output) == 0 || nodeID == "" {
		return payload
	}
	steps, ok := payload["steps"].(map[string]interface{})
	if !ok {
		steps = map[string]interface{}{}
		payload["steps"] = steps
	}
	steps[nodeID] = output
	return payload
}

func scheduleSuccessors(ctx context.Context, queries *repository.Queries, queue utils.Queue, run repository.WorkflowRun, nodeID string, payload map[string]interface{}) {
	graph := run.GraphSnapshot
	for _, edge := range graph.Outgoing(nodeID) {
		if edge.When != nil && !EvaluateConditions(*edge.When, payload) {
			continue
		}
		if !nodeReady(ctx, queries, graph, run.ID, edge.To) {
			continue
		}
		queueNode(ctx, queries, queue, run, edge.To)
	}
}

// nodeReady applies the target's join policy: all incoming sources must have
// succeeded, or any one of them for join=any.
func nodeReady(ctx context.Context, queries *repository.Queries, graph WorkflowGraph, runID uuid.UUID, nodeID string) bool {
	incoming := graph.Incoming(nodeID)
	if len(incoming) == 0 {
		return true
	}
	if nodeJoin(graph, nodeID) == "any" {
		return true
	}
	for _, edge := range incoming {
		node, err := queries.GetWorkflowRunNode(ctx, repository.GetWorkflowRunNodeParams{RunID: runID, NodeID: edge.From})
		if err != nil || node.Status != "success" {
			return false
		}
	}
	return true
}

func finishNodeFailed(ctx context.Context, queries *repository.Queries, queue utils.Queue, run repository.WorkflowRun, nodeID string, msg string) {
	_ = queries.FinishWorkflowRunNode(ctx, repository.FinishWorkflowRunNodeParams{
		RunID: run.ID, NodeID: nodeID, Status: "failed", Error: &msg,
	})
	_ = queries.CancelWorkflowRunNodes(ctx, run.ID)
	setRunStatus(ctx, queries, run.ID, run.WorkspaceID, RunStatusFailed, &msg)
}

// nodeSummary is what refreshRunStatus needs to decide the run status.
type nodeSummary struct {
	active, waiting int
	failed          bool
	earliestResume  pgtype.Timestamptz
}

// summarizeNodes classifies node rows: pending is deliberately not active, a
// waiting node contributes its resume time.
func summarizeNodes(nodes []repository.WorkflowRunNode) nodeSummary {
	summary := nodeSummary{}
	for _, node := range nodes {
		switch node.Status {
		case "queued", "running":
			summary.active++
		case "waiting":
			summary.waiting++
			if node.ResumeAt.Valid && (!summary.earliestResume.Valid || node.ResumeAt.Time.Before(summary.earliestResume.Time)) {
				summary.earliestResume = node.ResumeAt
			}
		case "failed":
			summary.failed = true
		}
	}
	return summary
}

// refreshRunStatus derives the run status from its nodes. When nothing can
// make progress anymore, leftover pending nodes are skipped and the run ends.
func refreshRunStatus(ctx context.Context, queries *repository.Queries, runID uuid.UUID, workspaceID uuid.UUID) {
	run, err := queries.GetWorkflowRunById(ctx, repository.GetWorkflowRunByIdParams{ID: runID, WorkspaceID: workspaceID})
	if err != nil {
		return
	}
	if isTerminalRunStatus(run.Status) {
		return
	}
	if run.CancelRequestedAt.Valid {
		_ = queries.CancelWorkflowRunNodes(ctx, runID)
		setRunStatus(ctx, queries, runID, workspaceID, RunStatusCanceled, nil)
		return
	}

	nodes, err := queries.ListWorkflowRunNodes(ctx, runID)
	if err != nil {
		return
	}
	// pending is not active: a node whose edge condition never fired would
	// keep the run "running" forever
	summary := summarizeNodes(nodes)
	active, waiting, failed := summary.active, summary.waiting, summary.failed
	earliestResume := summary.earliestResume

	if active == 0 && waiting == 0 {
		_ = queries.SkipPendingWorkflowRunNodes(ctx, runID)

		status := RunStatusSuccess
		var errMsg *string
		if failed {
			status = RunStatusFailed
			if refreshed, err := queries.ListWorkflowRunNodes(ctx, runID); err == nil {
				for _, node := range refreshed {
					if node.Status == "failed" && node.Error != nil {
						errMsg = node.Error
						break
					}
				}
			}
		}

		// atomic finalize: if a parallel node queued a successor after our read,
		// the guard refuses and the run keeps going instead
		if _, err := queries.FinalizeWorkflowRunIfIdle(ctx, repository.FinalizeWorkflowRunIfIdleParams{
			Status:      status,
			Error:       errMsg,
			ID:          runID,
			WorkspaceID: workspaceID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				setRunStatus(ctx, queries, runID, workspaceID, RunStatusRunning, nil)
			}
			return
		}
		if wf, err := queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: run.WorkflowID, WorkspaceID: workspaceID}); err == nil {
			msg := ""
			if errMsg != nil {
				msg = *errMsg
			}
			recordRunOutcome(ctx, queries, wf, runID, status, msg)
		}
		return
	}

	if active == 0 {
		// only waiting nodes are left: park the run until the earliest one is
		// due, so the scheduler (queue or inline) resumes it
		if earliestResume.Valid {
			_ = queries.SetWorkflowRunResumeAt(ctx, repository.SetWorkflowRunResumeAtParams{
				ResumeAt:    earliestResume,
				ID:          runID,
				WorkspaceID: workspaceID,
			})
			return
		}
		setRunStatus(ctx, queries, runID, workspaceID, RunStatusWaiting, nil)
		return
	}
	setRunStatus(ctx, queries, runID, workspaceID, RunStatusRunning, nil)
}

// EnqueueNode sends one node job, used by the API when a failed node is
// retried from run history.
func EnqueueNode(runID uuid.UUID, workspaceID uuid.UUID, nodeID string) error {
	if jobQueue == nil {
		return errQueueNotConfigured
	}
	return jobQueue.Send(context.Background(), encodeJob(Job{RunID: runID.String(), WorkspaceID: workspaceID.String(), NodeID: nodeID}))
}

// ResumeDueWorkflowRunNodes wakes delayed nodes whose resume time passed.
func ResumeDueWorkflowRunNodes(ctx context.Context, queries *repository.Queries) {
	if jobQueue == nil {
		return
	}
	nodes, err := queries.ListDueWorkflowRunNodes(ctx)
	if err != nil {
		return
	}
	for _, node := range nodes {
		queued, err := queries.QueueWaitingWorkflowRunNode(ctx, repository.QueueWaitingWorkflowRunNodeParams{RunID: node.RunID, NodeID: node.NodeID})
		if err != nil {
			continue
		}
		_ = jobQueue.Send(ctx, encodeJob(Job{
			RunID:       node.RunID.String(),
			WorkspaceID: node.WorkspaceID.String(),
			NodeID:      queued.NodeID,
		}))
		refreshRunStatus(ctx, queries, node.RunID, node.WorkspaceID)
	}
}

// applyGraphConditions evaluates the workflow-level conditions once. It returns
// false (and marks the run skipped) when they do not match, so a graph run
// honors the same gate as a linear one.
func applyGraphConditions(ctx context.Context, queries *repository.Queries, wf repository.Workflow, run repository.WorkflowRun) bool {
	if run.ConditionsMatched != nil {
		return *run.ConditionsMatched
	}
	matched := EvaluateConditions(wf.Conditions, run.TriggerPayload)
	if matched {
		return true
	}
	run.ConditionsMatched = &matched
	reason := "conditions not met"
	persistRun(ctx, queries, run, RunStatusSkipped, run.ActionLog, run.NextActionIndex, pgtype.Timestamptz{}, &reason, true)
	auditRun(ctx, queries, wf, run, RunStatusSkipped, reason)
	return false
}

// loadHeldPermissions is the permission ceiling shared by linear and graph
// execution: the workflow owner's current access.
func loadHeldPermissions(ctx context.Context, queries *repository.Queries, wf repository.Workflow) (repository.RolePermissions, error) {
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID: wf.CreatedByID, WorkspaceID: wf.WorkspaceID,
	})
	if err != nil || !member {
		return nil, fmt.Errorf("workflow owner is no longer a member of this workspace")
	}
	held, err := permissionservice.GetUserPermissions(ctx, wf.CreatedByID, wf.WorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("could not load the workflow owner's permissions")
	}
	return held, nil
}

// setRunStatus writes the derived run status; terminal statuses stamp finished_at.
func setRunStatus(ctx context.Context, queries *repository.Queries, runID uuid.UUID, workspaceID uuid.UUID, status string, errMsg *string) {
	_ = queries.SetWorkflowRunStatus(ctx, repository.SetWorkflowRunStatusParams{
		ID:          runID,
		WorkspaceID: workspaceID,
		Status:      status,
		Error:       errMsg,
		Finished:    isTerminalRunStatus(status),
	})
}
