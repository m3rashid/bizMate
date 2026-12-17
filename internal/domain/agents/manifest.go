package agents

import "strings"

// ToolSource declares where a tool family lives; the registry test enforces it to prevent divergent implementations.
type ToolSource struct {
	Module        string
	Authoritative string
	// Exceptions maps a tool name to why it may still bind elsewhere.
	Exceptions map[string]string
}

// toolManifest: the table of authoritative implementations; change it here first, bypassing tools fail until migrated.
var toolManifest = []ToolSource{
	{Module: "activity", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "approvals", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "calendar", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "events", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "forms", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "members", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "notifications", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "projects", Authoritative: "bizMate/internal/domain/agents"},
	{
		Module:        "tasks",
		Authoritative: "bizMate/internal/services/tasks",
		Exceptions: map[string]string{
			"tasks.list": "no service List yet; still reads through agents/tools_read.go",
		},
	},
	{Module: "workflows", Authoritative: "bizMate/internal/domain/agents"},
	{Module: "workspace", Authoritative: "bizMate/internal/domain/agents"},
}

// moduleOf is the tool family: the part of the name before the first dot.
func moduleOf(toolName string) string {
	if i := strings.IndexByte(toolName, '.'); i > 0 {
		return toolName[:i]
	}
	return toolName
}
