package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	agentruntime "bizMate/internal/domain/agents/runtime"
	permissionservice "bizMate/internal/services/permissions"
)

type scriptedProvider struct {
	turns    [][]agentruntime.Event
	requests []agentruntime.Request
	index    int
	failNext bool
}

func (p *scriptedProvider) Name() string { return "scripted" }

func (p *scriptedProvider) Stream(ctx context.Context, req agentruntime.Request) (<-chan agentruntime.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.failNext {
		p.failNext = false
		return nil, errors.New("provider down")
	}
	p.requests = append(p.requests, req)
	if p.index >= len(p.turns) {
		return nil, errors.New("no scripted turn left")
	}
	turn := p.turns[p.index]
	p.index++

	events := make(chan agentruntime.Event, len(turn)+1)
	for _, event := range turn {
		events <- event
	}
	close(events)
	return events, nil
}

type fakeInvoker struct {
	calls  []string
	result ToolResult
	err    error
}

func (f *fakeInvoker) Invoke(_ context.Context, _ ToolEnv, name string, _ json.RawMessage) (ToolResult, error) {
	f.calls = append(f.calls, name)
	return f.result, f.err
}

func toolCallEvent(id, name, arguments string) agentruntime.Event {
	return agentruntime.Event{
		Kind:     agentruntime.EventToolCall,
		ToolCall: &agentruntime.ToolCall{ID: id, Name: name, Arguments: json.RawMessage(arguments)},
	}
}

func textEvent(text string) agentruntime.Event {
	return agentruntime.Event{Kind: agentruntime.EventTextDelta, Text: text}
}

func testLoop(provider agentruntime.Provider, invoker ToolInvoker, config LoopConfig) *Loop {
	return NewLoop(provider, invoker, NewRegistry(testTool("tasks.list", MCPTierRead)), config)
}

func TestLoopRunsToolThenAnswers(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{
		{
			textEvent("Checking."),
			toolCallEvent("call_1", "tasks.list", `{}`),
			{Kind: agentruntime.EventUsage, Usage: &agentruntime.Usage{InputTokens: 3, OutputTokens: 2}},
		},
		{
			textEvent("Two tasks."),
			{Kind: agentruntime.EventUsage, Usage: &agentruntime.Usage{InputTokens: 5, OutputTokens: 1}},
		},
	}}
	invoker := &fakeInvoker{result: ToolResult{Content: "Found 2 tasks."}}
	loop := testLoop(provider, invoker, LoopConfig{MaxSteps: 5, MaxToolCalls: 5})

	events := []LoopEvent{}
	result, err := loop.Run(
		context.Background(),
		ToolEnv{},
		"system",
		[]agentruntime.Message{{Role: agentruntime.RoleUser, Content: "how many?"}},
		func(event LoopEvent) { events = append(events, event) },
	)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Steps != 2 || result.ToolCalls != 1 {
		t.Fatalf("steps/tool calls = %d/%d, want 2/1", result.Steps, result.ToolCalls)
	}
	if result.FinalText != "Two tasks." {
		t.Fatalf("final text = %q", result.FinalText)
	}
	if result.Usage.InputTokens != 8 || result.Usage.OutputTokens != 3 {
		t.Fatalf("usage = %+v, want 8/3", result.Usage)
	}
	if len(invoker.calls) != 1 || invoker.calls[0] != "tasks.list" {
		t.Fatalf("tool calls = %v", invoker.calls)
	}

	// the second model turn must see the assistant tool call and its result
	history := provider.requests[1].Messages
	if len(history) != 3 {
		t.Fatalf("history length = %d, want user + assistant + tool", len(history))
	}
	if history[1].Role != agentruntime.RoleAssistant || len(history[1].ToolCalls) != 1 {
		t.Fatalf("assistant tool call missing: %+v", history[1])
	}
	if history[2].Role != agentruntime.RoleTool || history[2].ToolCallID != "call_1" {
		t.Fatalf("tool result message wrong: %+v", history[2])
	}
	if !strings.Contains(history[2].Content, `trust="untrusted"`) || !strings.Contains(history[2].Content, "Found 2 tasks.") {
		t.Fatalf("tool result is not wrapped as untrusted: %q", history[2].Content)
	}

	last := events[len(events)-1]
	if last.Kind != LoopEventDone {
		t.Fatalf("last event = %q, want done", last.Kind)
	}
}

func TestLoopStopsAtStepLimit(t *testing.T) {
	turn := []agentruntime.Event{toolCallEvent("call_1", "tasks.list", `{}`)}
	provider := &scriptedProvider{turns: [][]agentruntime.Event{turn, turn}}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxSteps: 2, MaxToolCalls: 10})

	if _, err := loop.Run(context.Background(), ToolEnv{}, "", nil, nil); !errors.Is(err, ErrStepLimit) {
		t.Fatalf("err = %v, want ErrStepLimit", err)
	}
}

func TestLoopStopsAtToolCallLimit(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{{
		toolCallEvent("call_1", "tasks.list", `{}`),
		toolCallEvent("call_2", "tasks.list", `{}`),
	}}}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxSteps: 5, MaxToolCalls: 1})

	if _, err := loop.Run(context.Background(), ToolEnv{}, "", nil, nil); !errors.Is(err, ErrToolCallLimit) {
		t.Fatalf("err = %v, want ErrToolCallLimit", err)
	}
}

func TestLoopDeniedToolFeedsBack(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{
		{toolCallEvent("call_1", "tasks.list", `{}`)},
		{textEvent("I cannot do that.")},
	}}
	invoker := &fakeInvoker{err: &DeniedError{Reason: permissionservice.ReasonOwnerLostPermission}}
	loop := testLoop(provider, invoker, LoopConfig{MaxSteps: 5, MaxToolCalls: 5})

	events := []LoopEvent{}
	result, err := loop.Run(context.Background(), ToolEnv{}, "", nil, func(event LoopEvent) { events = append(events, event) })
	if err != nil {
		t.Fatalf("a denied tool must not fail the run: %v", err)
	}
	if result.FinalText != "I cannot do that." {
		t.Fatalf("final text = %q", result.FinalText)
	}

	history := provider.requests[1].Messages
	toolMessage := history[len(history)-1]
	if toolMessage.Role != agentruntime.RoleTool || !strings.Contains(toolMessage.Content, "Permission denied") {
		t.Fatalf("denied tool must be fed back as a tool message: %+v", toolMessage)
	}

	denied := false
	for _, event := range events {
		if event.Kind == LoopEventToolResult && event.Denied {
			denied = true
		}
	}
	if !denied {
		t.Fatal("denied tool result event missing")
	}
}

type fakeApprovalInvoker struct{}

func (fakeApprovalInvoker) Invoke(context.Context, ToolEnv, string, json.RawMessage) (ToolResult, error) {
	return ToolResult{}, ErrApprovalRequired
}

func TestLoopStopsForApproval(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{
		{toolCallEvent("call_1", "tasks.create", `{"title":"Write docs"}`)},
	}}
	loop := NewLoop(provider, fakeApprovalInvoker{}, NewRegistry(testTool("tasks.create", MCPTierAct)), LoopConfig{MaxSteps: 5, MaxToolCalls: 5})

	if _, err := loop.Run(context.Background(), ToolEnv{}, "", nil, nil); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("err = %v, want ErrApprovalRequired", err)
	}
	if provider.index != 1 {
		t.Fatal("the loop must not continue after a proposal")
	}
}

func TestEstimateTokens(t *testing.T) {
	if got := estimateTokens("", nil, 100); got != 101 {
		t.Fatalf("estimateTokens(empty) = %d, want 101", got)
	}
	larger := estimateTokens("1234", []agentruntime.Message{{Content: "1234"}}, 100)
	if larger != 103 {
		t.Fatalf("estimateTokens(with prompt) = %d, want 103", larger)
	}
}

type fakeMeter struct {
	reserved   []int
	settled    []int
	released   int
	reserveErr error
}

type fakeReservation struct{ meter *fakeMeter }

func (r fakeReservation) Settle(actual int) error {
	r.meter.settled = append(r.meter.settled, actual)
	return nil
}
func (r fakeReservation) Release() error { r.meter.released++; return nil }

func (m *fakeMeter) Reserve(_ context.Context, estimate int) (Reservation, error) {
	m.reserved = append(m.reserved, estimate)
	if m.reserveErr != nil {
		return nil, m.reserveErr
	}
	return fakeReservation{meter: m}, nil
}

func TestLoopMetersEachModelCall(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{
		{textEvent("first"), toolCallEvent("call_1", "tasks.list", `{}`), {Kind: agentruntime.EventUsage, Usage: &agentruntime.Usage{InputTokens: 3, OutputTokens: 2}}},
		{textEvent("second"), {Kind: agentruntime.EventUsage, Usage: &agentruntime.Usage{InputTokens: 4, OutputTokens: 2}}},
	}}
	meter := &fakeMeter{}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxTokens: 100})
	loop.Meter = meter

	result, err := loop.Run(context.Background(), ToolEnv{}, "", nil, nil)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(meter.reserved) != 2 || meter.reserved[0] != 101 || meter.reserved[1] <= meter.reserved[0] {
		t.Fatalf("reserved = %v, want two growing reservations starting at 101", meter.reserved)
	}
	if len(meter.settled) != 2 || meter.settled[0] != 5 || meter.settled[1] != 6 {
		t.Fatalf("settled = %v, want [5 6]", meter.settled)
	}
	if result.Usage.InputTokens != 7 || result.Usage.OutputTokens != 4 {
		t.Fatalf("run usage = %+v", result.Usage)
	}
}

func TestLoopReleasesReservationWhenStreamFails(t *testing.T) {
	provider := &scriptedProvider{}
	provider.failNext = true
	meter := &fakeMeter{}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxTokens: 100})
	loop.Meter = meter

	if _, err := loop.Run(context.Background(), ToolEnv{}, "", nil, nil); err == nil {
		t.Fatal("expected error")
	}
	if meter.released != 1 {
		t.Fatalf("released = %d, want 1", meter.released)
	}
}

func TestLoopStopsAtRateLimit(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{{textEvent("hi")}}}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{})
	loop.Limiter = func(context.Context) (bool, error) { return false, nil }

	if _, err := loop.Run(context.Background(), ToolEnv{}, "", nil, nil); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if len(provider.requests) != 0 {
		t.Fatal("no model call may happen after a rate-limit denial")
	}
}

func TestLoopHonorsCanceledContext(t *testing.T) {
	provider := &scriptedProvider{}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := loop.Run(ctx, ToolEnv{}, "", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(provider.requests) != 0 {
		t.Fatal("canceled context must not start a model call")
	}
}

func TestLoopTrimsHistoryToContextCap(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{{textEvent("done")}}}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxSteps: 2, MaxContextTokens: 200, MaxTokens: 50})

	history := []agentruntime.Message{{Role: agentruntime.RoleUser, Content: strings.Repeat("x", 8000)}}
	if _, err := loop.Run(context.Background(), ToolEnv{}, "system", history, nil); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	request := provider.requests[0]
	if got := estimateTokens(request.System, request.Messages, request.MaxTokens); got > 200 {
		t.Fatalf("request estimate %d is over the 200 cap", got)
	}
}

func TestLoopFailsOnProviderStreamError(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{{{Kind: agentruntime.EventError, Text: "boom"}}}}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxSteps: 2})

	if _, err := loop.Run(context.Background(), ToolEnv{}, "system", nil, nil); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want a stream error mentioning boom", err)
	}
}

func TestLoopStopsWhenRunIsCanceled(t *testing.T) {
	provider := &scriptedProvider{turns: [][]agentruntime.Event{{textEvent("done")}}}
	loop := testLoop(provider, &fakeInvoker{}, LoopConfig{MaxSteps: 2})
	loop.Stopped = func(context.Context) bool { return true }

	if _, err := loop.Run(context.Background(), ToolEnv{}, "system", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
