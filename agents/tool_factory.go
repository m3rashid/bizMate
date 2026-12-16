package agents

import (
	"context"
	"encoding/json"
	"reflect"
	"runtime"

	"bizMate/repository"
	"bizMate/services/permissions"

	"github.com/google/uuid"
)

// functionName is the fully-qualified name of a function value, e.g.
// "bizMate/services/tasks.Get". Closures report their enclosing file/function.
func functionName(fn any) string {
	if fn == nil {
		return ""
	}
	pc := reflect.ValueOf(fn).Pointer()
	f := runtime.FuncForPC(pc)
	if f == nil {
		return ""
	}
	return f.Name()
}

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
	TargetID    func(input json.RawMessage) (uuid.UUID, error)
	Summary     func(Out) string
	// Prepare lets a binding inject context the model must not provide (the
	// proposed object id, provenance). It runs after decoding.
	Prepare func(*In, ToolEnv)
}

// NewTool binds a service operation to the agent interface. The handler is
// pure plumbing: decode, call, summarize. Permission enforcement stays in
// Registry.Invoke, and approval routing in the executor.
func NewTool[In, Out any](name string, operation Operation[In, Out], options ToolOptions[In, Out]) Tool {
	return buildTool(name, functionName(operation), options, func(ctx context.Context, env ToolEnv, in In) (Out, error) {
		return operation(ctx, env.Actor, in)
	})
}

// NewQueriesTool binds an operation that needs the request's database handle.
// Use NewTool when the domain service can resolve its own dependencies.
func NewQueriesTool[In, Out any](name string, operation func(ctx context.Context, env ToolEnv, in In) (Out, error), options ToolOptions[In, Out]) Tool {
	return buildTool(name, functionName(operation), options, operation)
}

// NewReadTool is the read-only preset of NewQueriesTool.
func NewReadTool[In, Out any](name, description string, schema json.RawMessage, objectType repository.ObjectType, summary func(Out) string, operation func(ctx context.Context, env ToolEnv, in In) (Out, error)) Tool {
	return NewQueriesTool(name, operation, ToolOptions[In, Out]{
		Description: description,
		Schema:      schema,
		ObjectType:  objectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Summary:     summary,
	})
}

func buildTool[In, Out any](name, source string, options ToolOptions[In, Out], call func(ctx context.Context, env ToolEnv, in In) (Out, error)) Tool {
	return Tool{
		Name:        name,
		Source:      source,
		Description: options.Description,
		InputSchema: options.Schema,
		ObjectType:  options.ObjectType,
		Level:       options.Level,
		Risk:        options.Risk,
		MCPTier:     options.MCPTier,
		Undo:        options.Undo,
		TargetID:    options.TargetID,
		Handler: func(ctx context.Context, env ToolEnv, raw json.RawMessage) (ToolResult, error) {
			var input In
			if err := decodeInput(raw, &input); err != nil {
				return ToolResult{}, err
			}
			if options.Prepare != nil {
				options.Prepare(&input, env)
			}
			output, err := call(ctx, env, input)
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
