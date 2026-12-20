package agents

import (
	"context"
	"encoding/json"
	"reflect"
	"runtime"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

// functionName is the fully-qualified name of a function value; closures report their enclosing function.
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

// Operation is the canonical service shape a tool binds to: transport-free, actor-aware, typed.
// It receives the request's DB handle so services never resolve a global pool themselves.
type Operation[In, Out any] func(ctx context.Context, queries *repository.Queries, actor permissions.Actor, in In) (Out, error)

// ToolOptions is what the agent layer decides and the service cannot: model visibility and risk.
type ToolOptions[In, Out any] struct {
	Description string
	// Schema is only for In types owned by a service or contracts package; agents-local
	// inputs get their schema from tool_schemas_gen.go (see schema_gen_test.go).
	Schema     json.RawMessage
	ObjectType repository.ObjectType
	Level      repository.PermissionLevel
	Risk       Risk
	MCPTier    MCPTier
	Undo       UndoKind
	TargetID   func(input json.RawMessage) (uuid.UUID, error)
	Summary    func(Out) string
	// Link is the in-app path of the object a tool touched (e.g. "/forms/<id>/designer"); the workspace prefix is added.
	Link func(In, Out) string
	// Prepare injects context the model must not provide (proposed object id, provenance); runs after decoding.
	Prepare func(*In, ToolEnv)
}

// NewTool binds a service operation to the agent interface: decode, call, summarize; permissions in Registry.Invoke.
func NewTool[In, Out any](name string, operation Operation[In, Out], options ToolOptions[In, Out]) Tool {
	return buildTool(name, functionName(operation), options, func(ctx context.Context, env ToolEnv, in In) (Out, error) {
		return operation(ctx, env.Queries, env.Actor, in)
	})
}

// NewQueriesTool binds ops needing the request's DB handle; use NewTool when services resolve their dependencies.
func NewQueriesTool[In, Out any](name string, operation func(ctx context.Context, env ToolEnv, in In) (Out, error), options ToolOptions[In, Out]) Tool {
	return buildTool(name, functionName(operation), options, operation)
}

// NewReadTool is the read-only preset of NewQueriesTool.
func NewReadTool[In, Out any](name, description string, objectType repository.ObjectType, summary func(Out) string, operation func(ctx context.Context, env ToolEnv, in In) (Out, error)) Tool {
	return NewQueriesTool(name, operation, ToolOptions[In, Out]{
		Description: description,
		ObjectType:  objectType,
		Level:       repository.PermissionLevelRead,
		Risk:        RiskRead,
		MCPTier:     MCPTierRead,
		Summary:     summary,
	})
}

// toolSchemas holds the generated input schemas, filled by tool_schemas_gen.go.
var toolSchemas map[string]json.RawMessage

func buildTool[In, Out any](name, source string, options ToolOptions[In, Out], call func(ctx context.Context, env ToolEnv, in In) (Out, error)) Tool {
	schema := options.Schema
	if schema == nil {
		schema = toolSchemas[name]
	}
	return Tool{
		Name:        name,
		Source:      source,
		Description: options.Description,
		InputSchema: schema,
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
			link := ""
			if options.Link != nil {
				if path := options.Link(input, output); path != "" {
					link = "/app/" + env.Actor.WorkspaceID.String() + path
				}
			}
			return ToolResult{Content: summary, Data: output, Link: link}, nil
		},
	}
}
