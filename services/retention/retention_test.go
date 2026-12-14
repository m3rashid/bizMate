package retention

import (
	"context"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func TestRunClearsOldPromptsAndEvents(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID:             uuid.New(),
		WorkspaceID:    env.Workspace.ID,
		OwnerID:        env.User.ID,
		Kind:           "builtin",
		Name:           "Retention",
		ApprovalPolicy: "read_only",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}

	makeRun := func(prompt string) repository.AgentRun {
		run, err := env.Queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
			ID:          uuid.New(),
			AgentID:     agentRow.ID,
			WorkspaceID: env.Workspace.ID,
			OwnerID:     env.User.ID,
			Trigger:     "manual",
			Prompt:      prompt,
		})
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		return run
	}

	oldRun := makeRun("old secret")
	freshRun := makeRun("fresh prompt")

	oldEvent, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: oldRun.ID, Type: "text.delta", Payload: []byte(`{"text":"old"}`)})
	if err != nil {
		t.Fatalf("event: %v", err)
	}
	freshEvent, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: freshRun.ID, Type: "text.delta", Payload: []byte(`{"text":"fresh"}`)})
	if err != nil {
		t.Fatalf("event: %v", err)
	}

	if _, err := env.Pool.Exec(ctx, "update agent_runs set status = 'success', updated_at = now() - interval '100 days' where id = $1", oldRun.ID); err != nil {
		t.Fatalf("age run: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, "update agent_run_events set created_at = now() - interval '40 days' where id = $1", oldEvent.ID); err != nil {
		t.Fatalf("age event: %v", err)
	}

	stats, err := Run(ctx, env.Queries, DefaultConfig())
	if err != nil {
		t.Fatalf("retention: %v", err)
	}
	if stats.PromptsCleared < 1 || stats.EventsDeleted < 1 {
		t.Fatalf("stats = %+v", stats)
	}

	agedRun, err := env.Queries.GetAgentRun(ctx, oldRun.ID)
	if err != nil {
		t.Fatalf("reload run: %v", err)
	}
	if agedRun.Prompt != "" {
		t.Fatalf("old prompt kept: %q", agedRun.Prompt)
	}

	keptRun, err := env.Queries.GetAgentRun(ctx, freshRun.ID)
	if err != nil {
		t.Fatalf("reload fresh run: %v", err)
	}
	if keptRun.Prompt != "fresh prompt" {
		t.Fatalf("fresh prompt lost: %q", keptRun.Prompt)
	}

	oldEvents, err := env.Queries.ListAgentRunEventsAfter(ctx, repository.ListAgentRunEventsAfterParams{RunID: oldRun.ID, Seq: 0})
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(oldEvents) != 0 {
		t.Fatalf("old events kept: %d", len(oldEvents))
	}

	freshEvents, err := env.Queries.ListAgentRunEventsAfter(ctx, repository.ListAgentRunEventsAfterParams{RunID: freshRun.ID, Seq: 0})
	if err != nil {
		t.Fatalf("list fresh events: %v", err)
	}
	if len(freshEvents) != 1 || freshEvents[0].ID != freshEvent.ID {
		t.Fatalf("fresh event lost: %+v", freshEvents)
	}
}
