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
	{Module: "activity", Authoritative: "bizMate/agents"},
	{Module: "approvals", Authoritative: "bizMate/agents"},
	{Module: "calendar", Authoritative: "bizMate/agents"},
	{Module: "events", Authoritative: "bizMate/agents"},
	{Module: "forms", Authoritative: "bizMate/agents"},
	{Module: "members", Authoritative: "bizMate/agents"},
	{Module: "notifications", Authoritative: "bizMate/agents"},
	{Module: "projects", Authoritative: "bizMate/agents"},
	{
		Module:        "tasks",
		Authoritative: "bizMate/services/tasks",
		Exceptions: map[string]string{
			"tasks.list": "no service List yet; still reads through agents/tools_read.go",
		},
	},
	{Module: "workflows", Authoritative: "bizMate/agents"},
	{Module: "workspace", Authoritative: "bizMate/agents"},
}

// moduleOf is the tool family: the part of the name before the first dot.
func moduleOf(toolName string) string {
	if i := strings.IndexByte(toolName, '.'); i > 0 {
		return toolName[:i]
	}
	return toolName
}
