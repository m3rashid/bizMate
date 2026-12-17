package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"bizMate/dbx"
	"bizMate/jobs"
	"bizMate/repository"
	"bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// approvalInvoker: reads execute; writes are proposed for approval per the agent's policy.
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
			objectID, err := shared.GenerateUuidV7()
			if err != nil {
				return ToolResult{}, err
			}
			env.ObjectID = objectID
		}
		return i.registry.Invoke(ctx, env, name, input)
	}
	return i.propose(ctx, tool, input)
}

// ProposeAction persists an action and approval, parks the run, emits event, notifies owner; returns approval id.
func ProposeAction(ctx context.Context, queries *repository.Queries, run repository.AgentRun, agent repository.Agent, tool Tool, input json.RawMessage) (uuid.UUID, error) {
	objectID, err := shared.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}
	if tool.TargetID != nil {
		objectID, err = tool.TargetID(input)
		if err != nil {
			return uuid.Nil, err
		}
	}
	actionID, err := shared.GenerateUuidV7()
	if err != nil {
		return uuid.Nil, err
	}
	approvalID, err := shared.GenerateUuidV7()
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

	pgConn, err := dbx.GetPostgresDB()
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

	go jobs.LogInfo(repository.AgentEventActionProposed, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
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

// propose parks the run through the shared proposal path and asks the loop to stop.
func (i approvalInvoker) propose(ctx context.Context, tool Tool, input json.RawMessage) (ToolResult, error) {
	if _, err := ProposeAction(ctx, i.queries, i.run, i.agent, tool, input); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{}, ErrApprovalRequired
}

// ProposeExternalAction creates a run for an MCP call and proposes it; external clients never act autonomously in v1.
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

	runID, err := shared.GenerateUuidV7()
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
	go jobs.LogInfo(repository.AgentEventRunProposed, "", run.WorkspaceID, repository.AgentObjectType, proposalData)
	claimed, err := queries.ClaimAgentRun(ctx, run.ID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	approvalID, err := ProposeAction(ctx, queries, claimed, agentRow, tool, input)
	if err != nil {
		// the run was already claimed: without this it would stay running with no approval and no way for anyone to reach it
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
