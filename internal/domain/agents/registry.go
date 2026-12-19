// Package agents is the Fiber-free agent domain: tools, scope enforcement, execution. Shared by API, MCP and worker.
package agents

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"bizMate/internal/data/repository"
	agentruntime "bizMate/internal/domain/agents/runtime"
	permissionservice "bizMate/internal/services/permissions"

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

// Rank orders the tiers from none (0) to act (3), for scope checks.
func (t MCPTier) Rank() int {
	switch t {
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

type UndoKind string

const (
	UndoNone    UndoKind = ""
	UndoDelete  UndoKind = "delete"  // created objects are deleted
	UndoRestore UndoKind = "restore" // updated objects are restored from a snapshot
)

// ToolEnv: workspace-aware Queries (by argument, never ambient); ObjectID is the pre-generated id for a write.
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
	// Link is the in-app URL of the object the tool touched, shown to the user and the model.
	Link string
}

// ModelContent is what the model and external clients read: the summary plus the ready-made link,
// because the model copies what it sees and will link the object only if the URL is in front of it.
func (r ToolResult) ModelContent() string {
	if r.Link == "" {
		return r.Content
	}
	return r.Content + "\nLink: " + r.Link
}

type Tool struct {
	Name string
	// Source is the fully-qualified implementing function; the manifest test ensures no second implementation takes over.
	Source      string
	Description string
	InputSchema json.RawMessage
	ObjectType  repository.ObjectType
	Level       repository.PermissionLevel
	Risk        Risk
	MCPTier     MCPTier
	Undo        UndoKind
	// TargetID resolves the object a write operates on; create tools leave it nil and get a pre-generated id.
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

// Registry is the capability list shared by the runtime and MCP server; tools register once and duplicates panic.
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
		if tool.MCPTier.Rank() <= maxTier.Rank() {
			out = append(out, tool)
		}
	}
	return out
}

func (r *Registry) Check(ctx context.Context, env ToolEnv, name string) (Tool, permissionservice.Reason, error) {
	tool, ok := r.tools[name]
	if !ok {
		return Tool{}, "", ErrUnknownTool
	}
	reason, err := permissionservice.CanActor(ctx, env.Queries, env.Actor, tool.ObjectType, uuid.Nil, tool.Level)
	if err != nil {
		return tool, "", err
	}
	return tool, reason, nil
}

// Invoke enforces the actor's permission before running a tool; all callers go through here, nothing runs unchecked.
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

// DefaultRegistry is the capability set: read tools, approval-gated writes and approval polling.
func DefaultRegistry() *Registry {
	tools := append(ReadTools(), FormReadTools()...)
	tools = append(tools, NotificationReadTools()...)
	tools = append(tools, TaskExtraReadTools()...)
	tools = append(tools, CreateTools()...)
	tools = append(tools, FormWriteTools()...)
	tools = append(tools, ProjectWriteTools()...)
	tools = append(tools, NotificationWriteTools()...)
	tools = append(tools, WorkflowWriteTools()...)
	tools = append(tools, CalendarExtraTools()...)
	tools = append(tools, TaskExtraWriteTools()...)
	tools = append(tools, ApprovalStatusTool())
	return NewRegistry(tools...)
}
