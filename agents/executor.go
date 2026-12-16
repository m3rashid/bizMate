package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	agentruntime "bizMate/agents/runtime"
	"bizMate/repository"
	"bizMate/services/credits"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/services/ratelimit"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// DefaultRegistry is the v1 capability set: read tools, approval-gated writes
// and approval polling.
func DefaultRegistry() *Registry {
	tools := append(ReadTools(), CreateTools()...)
	tools = append(tools, ApprovalStatusTool())
	return NewRegistry(tools...)
}

func newProvider() (agentruntime.Provider, string, error) {
	model := strings.TrimSpace(utils.Env.AgentModel)
	if model == "" {
		return nil, "", errors.New("agent model is not configured")
	}

	switch utils.Env.AgentModelProvider {
	case "anthropic":
		if utils.Env.AgentApiKey == "" {
			return nil, "", errors.New("agent api key is not configured")
		}
		return agentruntime.NewAnthropic(utils.Env.AgentApiKey), model, nil
	default:
		return agentruntime.NewOpenAICompatible(utils.Env.AgentBaseUrl, utils.Env.AgentApiKey), model, nil
	}
}

func loopEventType(kind string) string {
	switch kind {
	case LoopEventTextDelta:
		return "text.delta"
	case LoopEventToolCall:
		return "tool.proposed"
	case LoopEventToolResult:
		return "tool.result"
	case LoopEventUsage:
		return "usage"
	case LoopEventDone:
		return "done"
	case "step_started":
		return "step.started"
	default:
		return kind
	}
}

const runTimeout = 10 * time.Minute

// ExecuteRun claims a queued run, drives the loop and persists every state
// change. It is safe to call twice: the second claim is a no-op.
func ExecuteRun(ctx context.Context, queries *repository.Queries, runID uuid.UUID) {
	store := RunStore{Queries: queries}

	run, ok, err := store.Claim(ctx, runID)
	if err != nil || !ok {
		return
	}

	// terminal writes must survive a canceled run context
	persistCtx := context.WithoutCancel(ctx)

	fail := func(code string) {
		_, _ = store.Transition(persistCtx, runID, "running", "failed", &code)
		_, _ = store.AppendEvent(persistCtx, runID, "run.failed", map[string]string{"code": code})
		go utils.LogInfo(repository.AgentEventRunFailed, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": runID.String(), "error_code": code,
		})
	}

	agentRow, err := queries.GetAgentById(ctx, run.AgentID)
	if err != nil {
		fail("agent_not_found")
		return
	}
	if agentRow.Status != "active" {
		fail("agent_inactive")
		return
	}
	// the workspace policy is the real gate: a queued run must not call the
	// model after an admin disabled agents
	policy, err := queries.GetWorkspaceAgentPolicy(ctx, run.WorkspaceID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		fail("agents_disabled")
		return
	}
	if err != nil {
		fail("policy_unavailable")
		return
	}

	provider, model, err := newProvider()
	if err != nil {
		fail("provider_not_configured")
		return
	}

	registry := DefaultRegistry()
	approvalFloor := LoadApprovalFloor(ctx, queries, run.WorkspaceID)
	invoker := approvalInvoker{registry: registry, queries: queries, run: run, agent: agentRow, approvalFloor: approvalFloor}
	loop := NewLoop(provider, invoker, registry, LoopConfig{
		Model:            model,
		MaxSteps:         utils.Env.AgentMaxSteps,
		MaxToolCalls:     utils.Env.AgentMaxToolCalls,
		MaxContextTokens: utils.Env.AgentMaxContextTokens,
	})
	if utils.Env.AgentMeteringEnabled {
		loop.Meter = NewCreditMeter(run.WorkspaceID, run.OwnerID, run.ID, uuid.Nil, run.Trigger == "schedule")
	}
	rateLimiter := ratelimit.Limiter{
		Queries:   queries,
		PerMinute: float64(utils.Env.AgentRateLimitPerMinute),
		Burst:     float64(utils.Env.AgentRateLimitBurst),
	}
	loop.Limiter = func(ctx context.Context) (bool, error) {
		return rateLimiter.Allow(ctx, run.OwnerID, run.WorkspaceID)
	}
	loop.Stopped = func(ctx context.Context) bool {
		current, err := queries.GetAgentRun(ctx, run.ID)
		if err == nil && current.Status == "canceled" {
			return true
		}
		currentAgent, err := queries.GetAgentById(ctx, run.AgentID)
		return err == nil && currentAgent.Status != "active"
	}

	env := ToolEnv{
		Actor: permissionservice.Actor{
			UserID:      run.OwnerID,
			WorkspaceID: run.WorkspaceID,
			AgentID:     &run.AgentID,
		},
		RunID:   run.ID,
		Queries: queries,
	}

	budgetWarned := 0
	warnBudget := func() {
		if budgetWarned >= 100 {
			return
		}
		period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

		// the allowance, the workspace pool and the background bucket are all
		// real limits; warn on whichever is closest to exhaustion
		type candidate struct {
			label   string
			account repository.CreditAccount
		}
		candidates := []candidate{}
		// a scheduled run never touches the owner's allowance, so it is not
		// their limit to warn about
		if run.Trigger != "schedule" {
			if a, err := queries.GetAllowanceAccount(ctx, repository.GetAllowanceAccountParams{
				WorkspaceID: run.WorkspaceID,
				UserID:      pgtype.UUID{Bytes: run.OwnerID, Valid: true},
				PeriodStart: period,
			}); err == nil {
				candidates = append(candidates, candidate{"allowance", a})
			}
		}
		if a, err := queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: run.WorkspaceID, PeriodStart: period}); err == nil {
			candidates = append(candidates, candidate{"workspace pool", a})
		}
		if a, err := queries.GetBackgroundAccount(ctx, repository.GetBackgroundAccountParams{WorkspaceID: run.WorkspaceID, PeriodStart: period}); err == nil {
			candidates = append(candidates, candidate{"background budget", a})
		}

		threshold := 0
		var hit candidate
		for _, c := range candidates {
			if c.account.Limit <= 0 {
				continue
			}
			used := c.account.Used + c.account.Reserved
			t := 0
			switch {
			case used >= c.account.Limit:
				t = 100
			case used*5 >= c.account.Limit*4: // 80%, integer arithmetic
				t = 80
			}
			if t > threshold {
				threshold, hit = t, c
			}
		}
		if threshold <= budgetWarned {
			return
		}
		budgetWarned = threshold

		event := "budget.warning"
		title := "Agent budget running low"
		body := fmt.Sprintf("Your agent has used 80%% of the %s.", hit.label)
		if threshold == 100 {
			event = "budget.exhausted"
			title = "Agent budget exhausted"
			body = fmt.Sprintf("Your agent has used the whole %s.", hit.label)
		}
		go utils.LogInfo(repository.AgentEventBudgetThreshold, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "threshold": fmt.Sprint(threshold),
		})
		_, _ = store.AppendEvent(persistCtx, runID, event, map[string]interface{}{
			"used": hit.account.Used, "reserved": hit.account.Reserved, "limit": hit.account.Limit, "account": hit.label,
		})
		notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, title, body,
			"/app/"+run.WorkspaceID.String()+"/usage", run.AgentID)
	}

	// streamed text is coalesced: one insert (and NOTIFY) per token would make
	// Postgres the bottleneck of every answer. Other events flush the buffer
	// first so the stored order still reads like the conversation.
	textBuffer := textDeltaBuffer{threshold: textFlushThreshold}
	flushText := func() {
		text := textBuffer.take()
		if text == "" {
			return
		}
		_, _ = store.AppendEvent(persistCtx, runID, loopEventType(LoopEventTextDelta), map[string]interface{}{
			"kind": LoopEventTextDelta, "text": text,
		})
	}

	emit := func(event LoopEvent) {
		if event.Kind == LoopEventTextDelta {
			if _, ready := textBuffer.add(event.Text); ready {
				flushText()
			}
			return
		}
		flushText()
		payload := map[string]interface{}{"kind": event.Kind}
		if event.Text != "" {
			payload["text"] = event.Text
		}
		if event.ToolName != "" {
			payload["tool"] = event.ToolName
		}
		if event.ToolCallID != "" {
			payload["toolCallId"] = event.ToolCallID
		}
		if event.Result != nil {
			payload["result"] = event.Result.Content
		}
		if event.Denied {
			payload["denied"] = true
		}
		if event.Usage != nil {
			payload["usage"] = event.Usage
			warnBudget()
		}
		_, _ = store.AppendEvent(persistCtx, runID, loopEventType(event.Kind), payload)
	}

	_, _ = store.AppendEvent(persistCtx, runID, "run.started", map[string]string{"model": model})
	go utils.LogInfo(repository.AgentEventRunStarted, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": runID.String(),
	})

	timeout := utils.Env.AgentRunTimeout
	if timeout <= 0 {
		timeout = runTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result, err := loop.Run(
		runCtx,
		env,
		agentSystemPrompt(),
		[]agentruntime.Message{{Role: agentruntime.RoleUser, Content: run.Prompt}},
		emit,
	)
	flushText()
	if err != nil {
		// the proposal already moved the run to waiting_approval
		if errors.Is(err, ErrApprovalRequired) {
			return
		}
		code := "run_failed"
		switch {
		case errors.Is(err, credits.ErrBudgetExhausted):
			code = "budget_exhausted"
		case errors.Is(err, ErrRateLimited):
			code = "rate_limited"
		case errors.Is(err, context.DeadlineExceeded):
			code = "timeout"
		case errors.Is(err, context.Canceled):
			code = "canceled"
			_, _ = store.Transition(persistCtx, runID, "running", "canceled", nil)
			_, _ = store.AppendEvent(persistCtx, runID, "run.canceled", nil)
		case errors.Is(err, ErrStepLimit):
			code = "step_limit"
		case errors.Is(err, ErrToolCallLimit):
			code = "tool_call_limit"
		}
		if code != "canceled" {
			// log the cause, never the prompt
			log.Println("agent: run failed:", code, err)
			fail(code)
		}
		return
	}

	_, _ = store.Transition(persistCtx, runID, "running", "success", nil)
	_, _ = store.AppendEvent(persistCtx, runID, "run.completed", map[string]interface{}{
		"steps":     result.Steps,
		"toolCalls": result.ToolCalls,
		"usage":     result.Usage,
	})
	go utils.LogInfo(repository.AgentEventRunCompleted, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": runID.String(),
	})
}

// ActorEnv builds the tool environment for a run's owner.
func ActorEnv(queries *repository.Queries, run repository.AgentRun) ToolEnv {
	return ToolEnv{
		Actor: permissionservice.Actor{
			UserID:      run.OwnerID,
			WorkspaceID: run.WorkspaceID,
			AgentID:     &run.AgentID,
		},
		RunID:   run.ID,
		Queries: queries,
	}
}

// ExecuteApprovedAction runs one action a human approved. It is idempotent:
// the claim only succeeds from the approved state.
func ExecuteApprovedAction(ctx context.Context, queries *repository.Queries, actionID uuid.UUID) {
	persistCtx := context.WithoutCancel(ctx)

	action, err := queries.ClaimAgentAction(ctx, actionID)
	if err != nil {
		return // already handled, rejected or not approved
	}

	fail := func(code string) {
		_, _ = queries.SetAgentActionStatus(persistCtx, repository.SetAgentActionStatusParams{
			ID:         action.ID,
			Status:     "failed",
			ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Status_2:   "executing",
		})
		_, _ = queries.UpdateAgentRunStatus(persistCtx, repository.UpdateAgentRunStatusParams{
			ID:        action.RunID,
			Status:    "failed",
			ErrorCode: &code,
			Status_2:  "running",
		})
	}

	run, err := queries.GetAgentRun(ctx, action.RunID)
	if err != nil {
		fail("run_not_found")
		return
	}
	claimedRun, err := queries.ClaimAgentRunForResume(ctx, run.ID)
	if err != nil {
		// the run was canceled while the approval was pending: fail the action
		// so nothing is left approved against a dead run
		_, _ = queries.SetAgentActionStatus(persistCtx, repository.SetAgentActionStatusParams{
			ID:         action.ID,
			Status:     "failed",
			ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Status_2:   "executing",
		})
		return
	}
	run = claimedRun

	// the budget can exhaust between the decision and the execution
	if exhausted, budgetErr := BudgetExhausted(ctx, queries, run); budgetErr != nil || exhausted {
		code := "budget_exhausted"
		if budgetErr != nil {
			code = "budget_check_failed"
		}
		fail(code)
		return
	}

	registry := DefaultRegistry()
	env := ActorEnv(queries, run)
	env.ActionID = action.ID
	env.ObjectID = action.ObjectID

	result, err := registry.Invoke(ctx, env, action.ToolName, action.Input)
	if err != nil {
		fail("tool_failed")
		return
	}

	stampUndoVersion(ctx, queries, run, action)
	_, _ = queries.SetAgentActionStatus(persistCtx, repository.SetAgentActionStatusParams{
		ID:         action.ID,
		Status:     "done",
		ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Status_2:   "executing",
	})

	store := RunStore{Queries: queries}
	_, _ = store.AppendEvent(persistCtx, run.ID, "tool.result", map[string]interface{}{"tool": action.ToolName, "result": result.Content})
	_, _ = store.AppendEvent(persistCtx, run.ID, "run.completed", map[string]interface{}{"steps": 1, "toolCalls": 1})
	_, _ = queries.UpdateAgentRunStatus(persistCtx, repository.UpdateAgentRunStatusParams{
		ID:       run.ID,
		Status:   "success",
		Status_2: "running",
	})

	go utils.LogInfo(repository.AgentEventActionExecuted, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(),
	})
}

// stampUndoVersion records the object's version after execution so undo can
// refuse to reverse an object that changed since, and restarts the 24h window
// from execution (an approval can wait days before it runs).
func stampUndoVersion(ctx context.Context, queries *repository.Queries, run repository.AgentRun, action repository.AgentAction) {
	if action.UndoPayload == nil {
		return
	}
	var payload undoPayload
	if json.Unmarshal(action.UndoPayload, &payload) != nil || payload.ObjectType != string(repository.TaskObjectType) {
		return
	}
	task, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: payload.ObjectID, WorkspaceID: run.WorkspaceID})
	if err != nil {
		return
	}
	version := task.UpdatedAt.Time
	payload.Version = &version
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = queries.SetAgentActionUndoPayload(ctx, repository.SetAgentActionUndoPayloadParams{
		ID:            action.ID,
		UndoPayload:   raw,
		UndoExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(undoWindow), Valid: true},
	})
}

const undoWindow = 24 * time.Hour

// LoadApprovalFloor reads the workspace approval floor into a lookup set.
func LoadApprovalFloor(ctx context.Context, queries *repository.Queries, workspaceID uuid.UUID) map[string]bool {
	floor := map[string]bool{}
	if policyRow, err := queries.GetWorkspaceAgentPolicy(ctx, workspaceID); err == nil {
		var objectTypes []string
		_ = json.Unmarshal(policyRow.ApprovalFloor, &objectTypes)
		for _, objectType := range objectTypes {
			floor[objectType] = true
		}
	}
	return floor
}

// NeedsHumanApproval is the shared write policy for the internal runtime and MCP.
func NeedsHumanApproval(tool Tool, approvalPolicy string, approvalFloor map[string]bool) bool {
	return needsHumanApproval(tool, approvalPolicy, approvalFloor)
}

// needsHumanApproval decides whether a write must be confirmed by a person.
// act-within-scope never covers high-risk writes or an approval-floor object.
func needsHumanApproval(tool Tool, approvalPolicy string, approvalFloor map[string]bool) bool {
	if tool.Risk == RiskRead {
		return false
	}
	if tool.Risk == RiskHighWrite || approvalFloor[string(tool.ObjectType)] {
		return true
	}
	return approvalPolicy != "act_within_scope"
}

// approvalInvoker sits between the loop and the registry: read tools execute,
// write tools are proposed for approval according to the agent's policy.
type approvalInvoker struct {
	registry      *Registry
	queries       *repository.Queries
	run           repository.AgentRun
	agent         repository.Agent
	approvalFloor map[string]bool
}

func (i approvalInvoker) Invoke(ctx context.Context, env ToolEnv, name string, input json.RawMessage) (ToolResult, error) {
	tool, reason, err := i.registry.Check(ctx, env, name)
	if err != nil {
		return ToolResult{}, err
	}
	if reason != permissionservice.ReasonAllowed {
		return ToolResult{}, &DeniedError{Reason: reason}
	}

	needsApproval := needsHumanApproval(tool, i.agent.ApprovalPolicy, i.approvalFloor)
	if !needsApproval {
		// act-within-scope creates still need the pre-generated object id
		if tool.Undo == UndoDelete {
			objectID, err := utils.GenerateUuidV7()
			if err != nil {
				return ToolResult{}, err
			}
			env.ObjectID = objectID
		}
		return i.registry.Invoke(ctx, env, name, input)
	}
	return i.propose(ctx, tool, input)
}

// ProposeAction persists an action and its approval, parks the run, emits the
// event and notifies the owner. It returns the approval id.
func ProposeAction(ctx context.Context, queries *repository.Queries, run repository.AgentRun, agent repository.Agent, tool Tool, input json.RawMessage) (uuid.UUID, error) {
	objectID, err := utils.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}
	if tool.TargetID != nil {
		objectID, err = tool.TargetID(input)
		if err != nil {
			return uuid.Nil, err
		}
	}
	actionID, err := utils.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}
	approvalID, err := utils.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}

	var snapshot json.RawMessage
	var assignees []uuid.UUID
	if tool.Undo == UndoRestore {
		task, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: objectID, WorkspaceID: run.WorkspaceID})
		if err != nil {
			return uuid.Nil, err
		}
		if snapshot, err = json.Marshal(task); err != nil {
			return uuid.Nil, err
		}
		if rows, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: objectID, WorkspaceID: run.WorkspaceID}); err == nil {
			for _, row := range rows {
				assignees = append(assignees, row.ID)
			}
		}
	}

	diff, undo, err := buildProposal(tool, objectID, input, snapshot)
	if err != nil {
		return uuid.Nil, err
	}
	if len(assignees) > 0 && undo != nil {
		var payload undoPayload
		if json.Unmarshal(undo, &payload) == nil {
			payload.Assignees = assignees
			undo, _ = json.Marshal(payload)
		}
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	// park the run first: if it is no longer running, nothing is proposed
	if _, err := txQueries.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID:       run.ID,
		Status:   "waiting_approval",
		Status_2: "running",
	}); err != nil {
		return uuid.Nil, err
	}

	operation := "create"
	if tool.Undo == UndoRestore {
		operation = "update"
	}
	action, err := txQueries.CreateAgentAction(ctx, repository.CreateAgentActionParams{
		ID:            actionID,
		RunID:         run.ID,
		ObjectType:    string(tool.ObjectType),
		ObjectID:      objectID,
		Operation:     operation,
		Input:         input,
		Diff:          diff,
		Risk:          riskName(tool.Risk),
		Status:        "pending_approval",
		ApprovalID:    pgtype.UUID{Bytes: approvalID, Valid: true},
		UndoPayload:   undo,
		UndoExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(undoWindow), Valid: true},
		ToolName:      tool.Name,
	})
	if err != nil {
		return uuid.Nil, err
	}

	if _, err := txQueries.CreateApprovalRequest(ctx, repository.CreateApprovalRequestParams{
		ID:       approvalID,
		ActionID: action.ID,
		OwnerID:  run.OwnerID,
	}); err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}

	store := RunStore{Queries: queries}
	_, _ = store.AppendEvent(ctx, run.ID, "approval.required", map[string]interface{}{
		"approvalId": approvalID.String(),
		"actionId":   actionID.String(),
		"tool":       tool.Name,
		"objectType": string(tool.ObjectType),
		"risk":       riskName(tool.Risk),
	})

	go utils.LogInfo(repository.AgentEventActionProposed, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(), "owner_id": run.OwnerID.String(), "action_id": actionID.String(),
	})

	notifications.NotifyAgentUser(
		ctx, queries, run.WorkspaceID, run.OwnerID,
		"Approval needed",
		fmt.Sprintf("%s wants to run %s", agent.Name, tool.Name),
		fmt.Sprintf("/app/%s/approvals", run.WorkspaceID),
		approvalID,
	)

	return approvalID, nil
}

// propose parks the run through the shared proposal path and asks the loop to
// stop.
func (i approvalInvoker) propose(ctx context.Context, tool Tool, input json.RawMessage) (ToolResult, error) {
	if _, err := ProposeAction(ctx, i.queries, i.run, i.agent, tool, input); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{}, ErrApprovalRequired
}

// ProposeExternalAction creates a run for an MCP call and proposes the action,
// always approval-gated: external clients never act autonomously in v1.
func ProposeExternalAction(ctx context.Context, queries *repository.Queries, actor permissionservice.Actor, tool Tool, input json.RawMessage) (uuid.UUID, uuid.UUID, error) {
	if actor.AgentID == nil {
		return uuid.Nil, uuid.Nil, errors.New("external action needs an agent")
	}

	reason, err := permissionservice.CanActor(ctx, actor, tool.ObjectType, uuid.Nil, tool.Level)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if reason != permissionservice.ReasonAllowed {
		return uuid.Nil, uuid.Nil, &DeniedError{Reason: reason}
	}

	agentRow, err := queries.GetAgentById(ctx, *actor.AgentID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	// a retried MCP call returns the existing proposal instead of a duplicate
	if existing, lookupErr := queries.FindPendingActionByInput(ctx, repository.FindPendingActionByInputParams{
		AgentID:  agentRow.ID,
		ToolName: tool.Name,
		Input:    input,
	}); lookupErr == nil && existing.ApprovalID.Valid {
		return uuid.UUID(existing.ApprovalID.Bytes), existing.RunID, nil
	}

	runID, err := utils.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	run, err := queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
		ID:          runID,
		AgentID:     agentRow.ID,
		WorkspaceID: actor.WorkspaceID,
		OwnerID:     actor.UserID,
		Trigger:     "mcp",
		Prompt:      "External agent requested " + tool.Name,
	})
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	proposalData := repository.LogData{
		"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": run.ID.String(),
	}
	if actor.ClientID != nil {
		proposalData["client_id"] = actor.ClientID.String()
	}
	go utils.LogInfo(repository.AgentEventRunProposed, "", run.WorkspaceID, repository.AgentObjectType, proposalData)
	claimed, err := queries.ClaimAgentRun(ctx, run.ID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	approvalID, err := ProposeAction(ctx, queries, claimed, agentRow, tool, input)
	if err != nil {
		// the run was already claimed: without this it would stay running with
		// no approval and no way for anyone to reach it
		code := "proposal_failed"
		_, _ = queries.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
			ID:        claimed.ID,
			Status:    "failed",
			ErrorCode: &code,
			Status_2:  "running",
		})
		return uuid.Nil, uuid.Nil, err
	}
	return approvalID, claimed.ID, nil
}
