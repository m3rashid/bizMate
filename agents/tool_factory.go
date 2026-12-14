package agents

import (
	"context"
	"encoding/json"

	"bizMate/repository"
	"bizMate/services/permissions"
)

// Operation is the canonical service shape a tool binds to: transport-free,
// actor-aware and typed. A service with this signature becomes a tool with
// one declarative line.
type Operation[In, Out any] func(ctx context.Context, actor permissions.Actor, in In) (Out, error)

// ToolOptions is everything the agent layer must decide and the service cannot:
// how the model sees the capability and how risky it is.
type ToolOptions[In, Out any] struct {
	Description string
	Schema      json.RawMessage
	ObjectType  repository.ObjectType
	Level       repository.PermissionLevel
	Risk        Risk
	MCPTier     MCPTier
	Undo        UndoKind
	Summary     func(Out) string
	// Prepare lets a binding inject context the model must not provide (the
	// proposed object id, provenance). It runs after decoding.
	Prepare func(*In, ToolEnv)
}

// NewTool binds a service operation to the agent interface. The handler is
// pure plumbing: decode, call, summarize. Permission enforcement stays in
// Registry.Invoke, and approval routing in the executor.
func NewTool[In, Out any](name string, operation Operation[In, Out], options ToolOptions[In, Out]) Tool {
	return Tool{
		Name:        name,
		Description: options.Description,
		InputSchema: options.Schema,
		ObjectType:  options.ObjectType,
		Level:       options.Level,
		Risk:        options.Risk,
		MCPTier:     options.MCPTier,
		Undo:        options.Undo,
		Handler: func(ctx context.Context, env ToolEnv, raw json.RawMessage) (ToolResult, error) {
			var input In
			if err := decodeInput(raw, &input); err != nil {
				return ToolResult{}, err
			}
			if options.Prepare != nil {
				options.Prepare(&input, env)
			}
			output, err := operation(ctx, env.Actor, input)
			if err != nil {
				return ToolResult{}, err
			}
			summary := ""
			if options.Summary != nil {
				summary = options.Summary(output)
			}
			return ToolResult{Content: summary, Data: output}, nil
		},
	}
}
