// Package agents is the Fiber-free agent domain: principals, the tool
// registry, scope enforcement and execution. It is shared by the HTTP API,
// the MCP server and the agent worker.
package agents

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	agentruntime "bizMate/agents/runtime"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"

	"github.com/google/uuid"
)

type Risk string

const (
	RiskRead      Risk = "read"
	RiskLowWrite  Risk = "low_write"
	RiskHighWrite Risk = "high_write"
)

type MCPTier string

const (
	MCPTierNone  MCPTier = "none"
	MCPTierRead  MCPTier = "read"
	MCPTierDraft MCPTier = "draft"
	MCPTierAct   MCPTier = "act"
)

func mcpTierRank(tier MCPTier) int {
	switch tier {
	case MCPTierRead:
		return 1
	case MCPTierDraft:
		return 2
	case MCPTierAct:
		return 3
	default:
		return 0
	}
}

// UndoKind says how an executed action can be reversed.
type UndoKind string

const (
	UndoNone    UndoKind = ""
	UndoDelete  UndoKind = "delete"  // created objects are deleted
	UndoRestore UndoKind = "restore" // updated objects are restored from a snapshot
)

// ToolEnv is what a tool handler is allowed to use. Queries are workspace-aware
// by argument, never by ambient state. ObjectID is the pre-generated id of the
// object a proposed action will create or change.
type ToolEnv struct {
	Actor    permissionservice.Actor
	RunID    uuid.UUID
	ActionID uuid.UUID
	ObjectID uuid.UUID
	Queries  *repository.Queries
}

type ToolResult struct {
	// Content is the human/model-readable summary.
	Content string
	// Data is the structured result returned to MCP clients.
	Data interface{}
}

type Tool struct {
	Name string
	// Source is the fully-qualified function that implements the tool, filled
	// by the tool factory. The manifest test compares it to the authoritative
	// path per module so a second implementation cannot silently take over.
	Source      string
	Description string
	InputSchema json.RawMessage
	ObjectType  repository.ObjectType
	Level       repository.PermissionLevel
	Risk        Risk
	MCPTier     MCPTier
	Undo        UndoKind
	// TargetID resolves the existing object a write operates on. Create tools
	// leave it nil and get a pre-generated id instead.
	TargetID func(input json.RawMessage) (uuid.UUID, error)
	Handler  func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error)
}

var (
	ErrUnknownTool  = errors.New("unknown tool")
	ErrInvalidInput = errors.New("invalid tool input")
)

// DeniedError carries the permission reason so callers can localize it.
type DeniedError struct {
	Reason permissionservice.Reason
}

func (e *DeniedError) Error() string {
	return "permission denied: " + string(e.Reason)
}

// Registry is the single capability list shared by the internal runtime and the
// MCP server. Tools are registered once at startup; duplicates are a
// programming error and panic.
type Registry struct {
	tools map[string]Tool
}

func NewRegistry(tools ...Tool) *Registry {
	registry := &Registry{tools: map[string]Tool{}}
	for _, tool := range tools {
		registry.Register(tool)
	}
	return registry
}

func (r *Registry) Register(tool Tool) {
	if tool.Name == "" || tool.Handler == nil {
		panic("agents: tool needs a name and a handler")
	}
	if !json.Valid(tool.InputSchema) {
		panic("agents: tool " + tool.Name + " has an invalid input schema")
	}
	if _, exists := r.tools[tool.Name]; exists {
		panic("agents: duplicate tool " + tool.Name)
	}
	r.tools[tool.Name] = tool
}

func (r *Registry) Get(name string) (Tool, bool) {
	tool, ok := r.tools[name]
	return tool, ok
}

// List returns tools sorted by name for deterministic prompts and responses.
func (r *Registry) List() []Tool {
	out := make([]Tool, 0, len(r.tools))
	for _, tool := range r.tools {
		out = append(out, tool)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ForMCP returns tools exposed at or below the allowed tier.
func (r *Registry) ForMCP(maxTier MCPTier) []Tool {
	out := []Tool{}
	for _, tool := range r.List() {
		if tool.MCPTier == MCPTierNone {
			continue
		}
		if mcpTierRank(tool.MCPTier) <= mcpTierRank(maxTier) {
			out = append(out, tool)
		}
	}
	return out
}

// Check resolves a tool and evaluates the actor's permission for it.
func (r *Registry) Check(ctx context.Context, env ToolEnv, name string) (Tool, permissionservice.Reason, error) {
	tool, ok := r.tools[name]
	if !ok {
		return Tool{}, "", ErrUnknownTool
	}
	reason, err := permissionservice.CanActor(ctx, env.Actor, tool.ObjectType, uuid.Nil, tool.Level)
	if err != nil {
		return tool, "", err
	}
	return tool, reason, nil
}

// Invoke enforces the actor's permission before running the tool. Every caller
// (internal executor, MCP pipeline) goes through here, so a tool can never be
// reached without the intersection check.
func (r *Registry) Invoke(ctx context.Context, env ToolEnv, name string, input json.RawMessage) (ToolResult, error) {
	tool, reason, err := r.Check(ctx, env, name)
	if err != nil {
		return ToolResult{}, err
	}
	if reason != permissionservice.ReasonAllowed {
		return ToolResult{}, &DeniedError{Reason: reason}
	}
	return tool.Handler(ctx, env, input)
}

// ToolSpecs converts registry tools to the provider-facing spec.
func ToolSpecs(tools []Tool) []agentruntime.ToolSpec {
	out := make([]agentruntime.ToolSpec, 0, len(tools))
	for _, tool := range tools {
		out = append(out, agentruntime.ToolSpec{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		})
	}
	return out
}
