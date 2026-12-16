package agents

import "strings"

// ToolSource declares where one tool family's implementation lives. The
// registry test enforces it: a tool bound outside Authoritative fails unless
// that exact tool is listed in Exceptions with a reason. This is what keeps a
// module from growing a second, silently divergent implementation.
type ToolSource struct {
	Module        string
	Authoritative string
	// Exceptions maps a tool name to why it may still bind elsewhere.
	Exceptions map[string]string
}

// toolManifest is the single table of authoritative implementations. When a
// module moves into a service, change its entry here first: every tool that
// still bypasses the service then fails the test until it is migrated or
// explicitly excepted.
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
