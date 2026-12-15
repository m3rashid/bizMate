package repository

// Agent activity event codes. They are written to the Mongo activity log with
// data.agent_id (and owner/client ids when relevant) so the feed can be
// filtered per agent. Keep this list in sync with web/src/utils/activity.ts.
const (
	AgentEventCreated           = "agent_created"
	AgentEventPaused            = "agent_paused"
	AgentEventResumed           = "agent_resumed"
	AgentEventArchived          = "agent_archived"
	AgentEventScopesUpdated     = "agent_scopes_updated"
	AgentEventPolicyUpdated     = "agent_policy_updated"
	AgentEventConnectionCreated = "agent_connection_created"
	AgentEventConnectionRevoked = "agent_connection_revoked"
	AgentEventActionProposed    = "agent_action_proposed"
	AgentEventActionApproved    = "agent_action_approved"
	AgentEventActionRejected    = "agent_action_rejected"
	AgentEventActionExecuted    = "agent_action_executed"
	AgentEventActionUndone      = "agent_action_undone"
	AgentEventBudgetThreshold   = "agent_budget_threshold"
	AgentEventRunProposed       = "agent_run_proposed"
	AgentEventRunStarted        = "agent_run_started"
	AgentEventRunCompleted      = "agent_run_completed"
	AgentEventRunFailed         = "agent_run_failed"
)

// AgentEventCodes is the catalog, used by tests and by the frontend mapping.
var AgentEventCodes = []string{
	AgentEventCreated,
	AgentEventPaused,
	AgentEventResumed,
	AgentEventArchived,
	AgentEventScopesUpdated,
	AgentEventPolicyUpdated,
	AgentEventConnectionCreated,
	AgentEventConnectionRevoked,
	AgentEventActionProposed,
	AgentEventActionApproved,
	AgentEventActionRejected,
	AgentEventActionExecuted,
	AgentEventActionUndone,
	AgentEventBudgetThreshold,
	AgentEventRunProposed,
	AgentEventRunStarted,
	AgentEventRunCompleted,
	AgentEventRunFailed,
}
