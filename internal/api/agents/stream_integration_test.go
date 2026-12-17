package agents

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

var streamMux = http.NewServeMux()

func TestMain(m *testing.M) {
	SetupHTTP("/api/{workspaceId}/agents", streamMux)
	os.Exit(harness.Main(m))
}

// Reconnecting to the SSE stream with Last-Event-ID must replay only later events, then end for a terminal run.
func TestStreamReplaysAfterLastEventID(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	agentRow, err := env.Queries.CreateAgent(ctx, repository.CreateAgentParams{
		ID: uuid.New(), WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID,
		Kind: "builtin", Name: "Stream agent", ApprovalPolicy: "read_only",
	})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}
	run, err := env.Queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
		ID: uuid.New(), AgentID: agentRow.ID, WorkspaceID: env.Workspace.ID, OwnerID: env.User.ID, Trigger: "manual",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// terminal: the stream ends once the replay is flushed
	if _, err := env.Pool.Exec(ctx, `update agent_runs set status = 'success' where id = $1`, run.ID); err != nil {
		t.Fatalf("finish run: %v", err)
	}

	first, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: run.ID, Type: "run.started", Payload: []byte(`{}`)})
	if err != nil {
		t.Fatalf("event 1: %v", err)
	}
	if _, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: run.ID, Type: "step.started", Payload: []byte(`{}`)}); err != nil {
		t.Fatalf("event 2: %v", err)
	}
	if _, err := env.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{RunID: run.ID, Type: "run.completed", Payload: []byte(`{}`)}); err != nil {
		t.Fatalf("event 3: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/%s/agents/runs/%s/stream", env.Workspace.ID, run.ID), nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "Bearer " + env.Token})
	req.Header.Set("Last-Event-ID", strconv.Itoa(int(first.Seq)))

	rec := httptest.NewRecorder()
	streamMux.ServeHTTP(rec, req)
	resp := rec.Result()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}
	text := string(body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, text)
	}
	if strings.Contains(text, fmt.Sprintf("id: %d\n", first.Seq)) {
		t.Fatalf("replayed an event at or before Last-Event-ID: %s", text)
	}
	for _, want := range []string{"run.started", "step.started", "run.completed"} {
		if want != "run.started" && !strings.Contains(text, want) {
			t.Fatalf("missing %s in replay: %s", want, text)
		}
	}
}
