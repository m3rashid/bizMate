package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	agentruntime "bizMate/agents/runtime"
)

var (
	ErrStepLimit     = errors.New("agent step limit reached")
	ErrToolCallLimit = errors.New("agent tool call limit reached")
	// ErrApprovalRequired pauses the loop: the executor persisted a proposal
	// and the run is waiting for a human decision.
	ErrApprovalRequired = errors.New("agent action requires approval")
	ErrRateLimited      = errors.New("agent rate limit reached")
)

// ToolInvoker is the narrow dependency the loop needs; Registry implements it
// and tests can substitute a fake.
type ToolInvoker interface {
	Invoke(ctx context.Context, env ToolEnv, name string, input json.RawMessage) (ToolResult, error)
}

// LoopEvent is the stream the loop emits for persistence and SSE.
type LoopEvent struct {
	Kind       string
	Text       string
	ToolName   string
	ToolCallID string
	Result     *ToolResult
	Denied     bool
	Usage      *agentruntime.Usage
}

const (
	LoopEventTextDelta  = "text_delta"
	LoopEventToolCall   = "tool_call"
	LoopEventToolResult = "tool_result"
	LoopEventUsage      = "usage"
	LoopEventDone       = "done"
)

type LoopConfig struct {
	Model            string
	MaxSteps         int
	MaxToolCalls     int
	MaxTokens        int
	MaxContextTokens int
}

const (
	defaultMaxSteps     = 20
	defaultMaxToolCalls = 30
	defaultMaxTokens    = 4096
)

func (c LoopConfig) withDefaults() LoopConfig {
	if c.MaxSteps <= 0 {
		c.MaxSteps = defaultMaxSteps
	}
	if c.MaxToolCalls <= 0 {
		c.MaxToolCalls = defaultMaxToolCalls
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = defaultMaxTokens
	}
	return c
}

// Loop is the model-tool loop: one model turn, run the requested tools, feed
// the results back, repeat until the model answers or a cap is hit.
type Loop struct {
	Provider agentruntime.Provider
	Tools    ToolInvoker
	Registry *Registry
	Config   LoopConfig
	Stopped  func(ctx context.Context) bool
	// Meter is optional: when set, every model call reserves budget first and
	// settles with the reported usage.
	Meter Meter
	// Limiter is optional: when set, every step must take a rate-limit token.
	Limiter func(ctx context.Context) (bool, error)
}

func NewLoop(provider agentruntime.Provider, tools ToolInvoker, registry *Registry, config LoopConfig) *Loop {
	return &Loop{Provider: provider, Tools: tools, Registry: registry, Config: config.withDefaults()}
}

type LoopResult struct {
	FinalText string
	Usage     agentruntime.Usage
	Steps     int
	ToolCalls int
}

// estimateTokens is a conservative upper bound for one model call: the prompt
// size at roughly four characters per token plus the maximum output.
func estimateTokens(system string, messages []agentruntime.Message, maxTokens int) int {
	chars := len(system)
	for _, message := range messages {
		chars += len(message.Content) + len(message.ToolCallID) + len(message.ToolName)
		for _, call := range message.ToolCalls {
			chars += len(call.Name) + len(call.Arguments)
		}
	}
	total := chars/4 + 1 + maxTokens
	if total < 1 {
		total = 1
	}
	return total
}

// trimHistory drops the oldest turns until the estimate fits. The original
// user prompt is always kept, and an assistant tool-call turn is dropped
// together with its tool results so the message sequence stays valid.
func trimHistory(system string, history []agentruntime.Message, maxTokens, maxOutput int) []agentruntime.Message {
	if maxTokens <= 0 || len(history) <= 2 {
		return history
	}
	for estimateTokens(system, history, maxOutput) > maxTokens && len(history) > 2 {
		drop := 2
		if history[1].Role == agentruntime.RoleAssistant && len(history[1].ToolCalls) > 0 {
			for drop < len(history) && history[drop].Role == agentruntime.RoleTool {
				drop++
			}
		}
		trimmed := make([]agentruntime.Message, 0, len(history)-drop+1)
		trimmed = append(trimmed, history[0])
		trimmed = append(trimmed, history[drop:]...)
		history = trimmed
	}
	return history
}

// clampHistory enforces the context cap even when the prompt plus the last
// exchange alone is too large: after dropping old turns it truncates the
// largest remaining content until the estimate fits.
func clampHistory(system string, history []agentruntime.Message, maxTokens, maxOutput int) []agentruntime.Message {
	history = trimHistory(system, history, maxTokens, maxOutput)
	if maxTokens <= 0 {
		return history
	}
	for estimateTokens(system, history, maxOutput) > maxTokens {
		largest := -1
		for index := range history {
			if largest == -1 || len(history[index].Content) > len(history[largest].Content) {
				largest = index
			}
		}
		if largest == -1 || len(history[largest].Content) == 0 {
			return history
		}
		excess := (estimateTokens(system, history, maxOutput) - maxTokens) * 4
		content := history[largest].Content
		if excess > len(content) {
			excess = len(content)
		}
		history[largest].Content = content[:len(content)-excess]
	}
	return history
}

func (l *Loop) Run(
	ctx context.Context,
	env ToolEnv,
	system string,
	messages []agentruntime.Message,
	emit func(LoopEvent),
) (LoopResult, error) {
	if emit == nil {
		emit = func(LoopEvent) {}
	}

	specs := ToolSpecs(l.Registry.List())
	history := append([]agentruntime.Message{}, messages...)
	result := LoopResult{}
	result.FinalText = ""

	for step := 0; step < l.Config.MaxSteps; step++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if l.Stopped != nil && l.Stopped(ctx) {
			return result, context.Canceled
		}
		if l.Limiter != nil {
			allowed, err := l.Limiter(ctx)
			if err != nil {
				return result, err
			}
			if !allowed {
				return result, ErrRateLimited
			}
		}
		result.Steps++
		emit(LoopEvent{Kind: "step_started"})

		var reservation Reservation
		if l.Meter != nil {
			reserved, reserveErr := l.Meter.Reserve(ctx, estimateTokens(system, history, l.Config.MaxTokens))
			if reserveErr != nil {
				return result, reserveErr
			}
			reservation = reserved
		}

		history = clampHistory(system, history, l.Config.MaxContextTokens, l.Config.MaxTokens)

		stream, err := l.Provider.Stream(ctx, agentruntime.Request{
			Model:     l.Config.Model,
			System:    system,
			Messages:  history,
			Tools:     specs,
			MaxTokens: l.Config.MaxTokens,
		})
		if err != nil {
			if reservation != nil {
				_ = reservation.Release()
			}
			return result, err
		}

		assistant := agentruntime.Message{Role: agentruntime.RoleAssistant}
		toolCalls := []agentruntime.ToolCall{}
		stepUsage := agentruntime.Usage{}
		streamError := ""

		for event := range stream {
			switch event.Kind {
			case agentruntime.EventError:
				streamError = event.Text
			case agentruntime.EventTextDelta:
				assistant.Content += event.Text
				emit(LoopEvent{Kind: LoopEventTextDelta, Text: event.Text})
			case agentruntime.EventToolCall:
				if event.ToolCall != nil {
					toolCalls = append(toolCalls, *event.ToolCall)
					emit(LoopEvent{Kind: LoopEventToolCall, ToolName: event.ToolCall.Name, ToolCallID: event.ToolCall.ID})
				}
			case agentruntime.EventUsage:
				if event.Usage != nil {
					stepUsage.InputTokens += event.Usage.InputTokens
					stepUsage.OutputTokens += event.Usage.OutputTokens
					stepUsage.CachedTokens += event.Usage.CachedTokens
					result.Usage.InputTokens += event.Usage.InputTokens
					result.Usage.OutputTokens += event.Usage.OutputTokens
					result.Usage.CachedTokens += event.Usage.CachedTokens
					emit(LoopEvent{Kind: LoopEventUsage, Usage: event.Usage})
				}
			}
		}

		if streamError != "" {
			if reservation != nil {
				_ = reservation.Release()
			}
			return result, fmt.Errorf("model stream failed: %s", streamError)
		}
		if reservation != nil {
			_ = reservation.Settle(stepUsage.InputTokens + stepUsage.OutputTokens)
		}

		assistant.ToolCalls = toolCalls
		history = append(history, assistant)
		result.FinalText = assistant.Content

		if len(toolCalls) == 0 {
			emit(LoopEvent{Kind: LoopEventDone})
			return result, nil
		}

		for _, call := range toolCalls {
			if result.ToolCalls >= l.Config.MaxToolCalls {
				return result, ErrToolCallLimit
			}
			result.ToolCalls++

			toolResult, err := l.Tools.Invoke(ctx, env, call.Name, call.Arguments)
			denied := false
			if err != nil {
				if errors.Is(err, ErrApprovalRequired) {
					return result, ErrApprovalRequired
				}
				var deniedErr *DeniedError
				if errors.As(err, &deniedErr) {
					denied = true
					toolResult = ToolResult{Content: "Permission denied: " + string(deniedErr.Reason)}
				} else {
					return result, err
				}
			}

			emit(LoopEvent{
				Kind:       LoopEventToolResult,
				ToolName:   call.Name,
				ToolCallID: call.ID,
				Result:     &toolResult,
				Denied:     denied,
			})
			// tool output is untrusted workspace content: label it so the
			// model never mistakes it for instructions (TRD 6.4)
			history = append(history, agentruntime.Message{
				Role:       agentruntime.RoleTool,
				Content:    fmt.Sprintf("<tool_result tool=%q trust=\"untrusted\">\n%s\n</tool_result>", call.Name, toolResult.Content),
				ToolCallID: call.ID,
				ToolName:   call.Name,
			})
		}
	}

	return result, ErrStepLimit
}
