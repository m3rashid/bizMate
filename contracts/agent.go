package contracts

import (
	"encoding/json"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// stringListFromRaw decodes a jsonb string array; empty or malformed JSON
// becomes an empty list, as the handlers did before.
func stringListFromRaw(raw []byte) []string {
	out := []string{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// numericFloat64 maps a numeric column to a JSON number.
func numericFloat64(value pgtype.Numeric) float64 {
	out, _ := value.Float64Value()
	return out.Float64
}

// Agent is one agent row.
type Agent struct {
	ID             uuid.UUID `json:"id"`
	WorkspaceID    uuid.UUID `json:"workspace_id"`
	OwnerID        uuid.UUID `json:"owner_id"`
	Kind           string    `json:"kind"`
	Name           string    `json:"name"`
	Avatar         string    `json:"avatar"`
	Status         string    `json:"status"`
	ApprovalPolicy string    `json:"approval_policy"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func AgentFromModel(agent repository.Agent) Agent {
	return Agent{
		ID:             agent.ID,
		WorkspaceID:    agent.WorkspaceID,
		OwnerID:        agent.OwnerID,
		Kind:           agent.Kind,
		Name:           agent.Name,
		Avatar:         agent.Avatar,
		Status:         agent.Status,
		ApprovalPolicy: agent.ApprovalPolicy,
		CreatedAt:      agent.CreatedAt.Time,
		UpdatedAt:      agent.UpdatedAt.Time,
	}
}

func AgentsFromModels(agents []repository.Agent) []Agent {
	out := make([]Agent, 0, len(agents))
	for _, agent := range agents {
		out = append(out, AgentFromModel(agent))
	}
	return out
}

// AgentScope is one permission scope granted to an agent.
type AgentScope struct {
	AgentID    uuid.UUID `json:"agent_id"`
	ObjectType string    `json:"object_type"`
	Level      int32     `json:"level"`
}

func AgentScopeFromModel(scope repository.AgentScope) AgentScope {
	return AgentScope{AgentID: scope.AgentID, ObjectType: scope.ObjectType, Level: scope.Level}
}

// AgentScopesFromModels keeps a nil list nil: the detail endpoint returned
// null when an agent had no scopes.
func AgentScopesFromModels(scopes []repository.AgentScope) []AgentScope {
	if scopes == nil {
		return nil
	}
	out := make([]AgentScope, 0, len(scopes))
	for _, scope := range scopes {
		out = append(out, AgentScopeFromModel(scope))
	}
	return out
}

// AgentDetail is the agent document plus its scopes. The agent fields are flat
// because tygo does not flatten Go embedding.
type AgentDetail struct {
	ID             uuid.UUID    `json:"id"`
	WorkspaceID    uuid.UUID    `json:"workspace_id"`
	OwnerID        uuid.UUID    `json:"owner_id"`
	Kind           string       `json:"kind"`
	Name           string       `json:"name"`
	Avatar         string       `json:"avatar"`
	Status         string       `json:"status"`
	ApprovalPolicy string       `json:"approval_policy"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	Scopes         []AgentScope `json:"scopes"`
}

func AgentDetailFromModel(agent repository.Agent, scopes []repository.AgentScope) AgentDetail {
	base := AgentFromModel(agent)
	return AgentDetail{
		ID:             base.ID,
		WorkspaceID:    base.WorkspaceID,
		OwnerID:        base.OwnerID,
		Kind:           base.Kind,
		Name:           base.Name,
		Avatar:         base.Avatar,
		Status:         base.Status,
		ApprovalPolicy: base.ApprovalPolicy,
		CreatedAt:      base.CreatedAt,
		UpdatedAt:      base.UpdatedAt,
		Scopes:         AgentScopesFromModels(scopes),
	}
}

// AgentRun is one run of an agent.
type AgentRun struct {
	ID              uuid.UUID `json:"id"`
	AgentID         uuid.UUID `json:"agent_id"`
	WorkspaceID     uuid.UUID `json:"workspace_id"`
	OwnerID         uuid.UUID `json:"owner_id"`
	Trigger         string    `json:"trigger"`
	Prompt          string    `json:"prompt"`
	Status          string    `json:"status"`
	CreditsReserved float64   `json:"credits_reserved"`
	CreditsSettled  float64   `json:"credits_settled"`
	ErrorCode       *string   `json:"error_code"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func AgentRunFromModel(run repository.AgentRun) AgentRun {
	return AgentRun{
		ID:              run.ID,
		AgentID:         run.AgentID,
		WorkspaceID:     run.WorkspaceID,
		OwnerID:         run.OwnerID,
		Trigger:         run.Trigger,
		Prompt:          run.Prompt,
		Status:          run.Status,
		CreditsReserved: numericFloat64(run.CreditsReserved),
		CreditsSettled:  numericFloat64(run.CreditsSettled),
		ErrorCode:       run.ErrorCode,
		CreatedAt:       run.CreatedAt.Time,
		UpdatedAt:       run.UpdatedAt.Time,
	}
}

func AgentRunsFromModels(runs []repository.AgentRun) []AgentRun {
	out := make([]AgentRun, 0, len(runs))
	for _, run := range runs {
		out = append(out, AgentRunFromModel(run))
	}
	return out
}

// AgentRunEvent is one stored event of a run. Payload stays bytes so the JSON
// encoding (base64 in the run endpoint) is unchanged.
type AgentRunEvent struct {
	ID        int64     `json:"id"`
	RunID     uuid.UUID `json:"run_id"`
	Seq       int32     `json:"seq"`
	Type      string    `json:"type"`
	Payload   []byte    `json:"payload"`
	CreatedAt time.Time `json:"created_at"`
}

func AgentRunEventFromModel(event repository.AgentRunEvent) AgentRunEvent {
	return AgentRunEvent{
		ID:        event.ID,
		RunID:     event.RunID,
		Seq:       event.Seq,
		Type:      event.Type,
		Payload:   event.Payload,
		CreatedAt: event.CreatedAt.Time,
	}
}

func AgentRunEventsFromModels(events []repository.AgentRunEvent) []AgentRunEvent {
	out := make([]AgentRunEvent, 0, len(events))
	for _, event := range events {
		out = append(out, AgentRunEventFromModel(event))
	}
	return out
}

// AgentRunDetail is one run with its event log.
type AgentRunDetail struct {
	Run    AgentRun        `json:"run"`
	Events []AgentRunEvent `json:"events"`
}

func AgentRunDetailFromModels(run repository.AgentRun, events []repository.AgentRunEvent) AgentRunDetail {
	return AgentRunDetail{Run: AgentRunFromModel(run), Events: AgentRunEventsFromModels(events)}
}

// AgentStreamEvent is one event emitted by the SSE stream endpoint.
type AgentStreamEvent struct {
	Seq       int32           `json:"seq"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"createdAt"`
}

// ApprovalRequest is one approval row.
type ApprovalRequest struct {
	ID           uuid.UUID  `json:"id"`
	ActionID     uuid.UUID  `json:"action_id"`
	OwnerID      uuid.UUID  `json:"owner_id"`
	ApproverID   *string    `json:"approver_id"`
	Status       string     `json:"status"`
	DecisionNote *string    `json:"decision_note"`
	DecidedAt    *time.Time `json:"decided_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

func ApprovalRequestFromModel(approval repository.ApprovalRequest) ApprovalRequest {
	return ApprovalRequest{
		ID:           approval.ID,
		ActionID:     approval.ActionID,
		OwnerID:      approval.OwnerID,
		ApproverID:   optionalUUID(approval.ApproverID),
		Status:       approval.Status,
		DecisionNote: approval.DecisionNote,
		DecidedAt:    optionalTime(approval.DecidedAt),
		CreatedAt:    approval.CreatedAt.Time,
	}
}

// ApprovalCard is one pending approval in the inbox list.
type ApprovalCard struct {
	ApprovalID uuid.UUID `json:"approval_id"`
	OwnerID    uuid.UUID `json:"owner_id"`
	CreatedAt  time.Time `json:"created_at"`
	ActionID   uuid.UUID `json:"action_id"`
	ToolName   string    `json:"tool_name"`
	Risk       string    `json:"risk"`
	ObjectType string    `json:"object_type"`
	ObjectID   uuid.UUID `json:"object_id"`
	RunID      uuid.UUID `json:"run_id"`
	Prompt     string    `json:"prompt"`
	RunStatus  string    `json:"run_status"`
	AgentID    uuid.UUID `json:"agent_id"`
	AgentName  string    `json:"agent_name"`
}

func ApprovalCardFromRow(row repository.ListPendingApprovalCardsRow) ApprovalCard {
	return ApprovalCard{
		ApprovalID: row.ApprovalID,
		OwnerID:    row.OwnerID,
		CreatedAt:  row.CreatedAt.Time,
		ActionID:   row.ActionID,
		ToolName:   row.ToolName,
		Risk:       row.Risk,
		ObjectType: row.ObjectType,
		ObjectID:   row.ObjectID,
		RunID:      row.RunID,
		Prompt:     row.Prompt,
		RunStatus:  row.RunStatus,
		AgentID:    row.AgentID,
		AgentName:  row.AgentName,
	}
}

func ApprovalCardsFromRows(rows []repository.ListPendingApprovalCardsRow) []ApprovalCard {
	out := make([]ApprovalCard, 0, len(rows))
	for _, row := range rows {
		out = append(out, ApprovalCardFromRow(row))
	}
	return out
}

// ApprovalAction is the proposed action shown on the approval detail page.
type ApprovalAction struct {
	ID            uuid.UUID       `json:"id"`
	ToolName      string          `json:"tool_name"`
	Risk          string          `json:"risk"`
	ObjectType    string          `json:"object_type"`
	ObjectID      uuid.UUID       `json:"object_id"`
	Status        string          `json:"status"`
	Input         json.RawMessage `json:"input"`
	Diff          json.RawMessage `json:"diff"`
	UndoExpiresAt *time.Time      `json:"undo_expires_at,omitempty"`
}

// ApprovalRun is the run an approval belongs to.
type ApprovalRun struct {
	ID     uuid.UUID `json:"id"`
	Prompt string    `json:"prompt"`
	Status string    `json:"status"`
}

// ApprovalAgent is the agent that proposed the action.
type ApprovalAgent struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ApprovalDetail is the full approval document.
type ApprovalDetail struct {
	Approval ApprovalRequest `json:"approval"`
	Action   ApprovalAction  `json:"action"`
	Run      ApprovalRun     `json:"run"`
	Agent    ApprovalAgent   `json:"agent"`
}

// AgentConnection is one external client connection.
type AgentConnection struct {
	ID            uuid.UUID  `json:"id"`
	AgentID       uuid.UUID  `json:"agent_id"`
	ClientID      uuid.UUID  `json:"client_id"`
	ClientName    string     `json:"client_name"`
	UserID        uuid.UUID  `json:"user_id"`
	Status        string     `json:"status"`
	Scopes        []string   `json:"scopes"`
	ToolCallCount int64      `json:"tool_call_count"`
	CreatedAt     *time.Time `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
}

func AgentConnectionFromModel(connection repository.AgentConnection, clientName string) AgentConnection {
	return AgentConnection{
		ID:            connection.ID,
		AgentID:       connection.AgentID,
		ClientID:      connection.ClientID,
		ClientName:    clientName,
		UserID:        connection.UserID,
		Status:        connection.Status,
		Scopes:        stringListFromRaw(connection.Scopes),
		ToolCallCount: connection.ToolCallCount,
		CreatedAt:     optionalTime(connection.CreatedAt),
		LastUsedAt:    optionalTime(connection.LastUsedAt),
		RevokedAt:     optionalTime(connection.RevokedAt),
	}
}

// AgentSchedule is one recurring run of an agent.
type AgentSchedule struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	AgentID     uuid.UUID  `json:"agent_id"`
	Prompt      string     `json:"prompt"`
	Schedule    string     `json:"schedule"`
	Timezone    string     `json:"timezone"`
	Enabled     bool       `json:"enabled"`
	LastRunAt   *time.Time `json:"last_run_at"`
	NextRunAt   *time.Time `json:"next_run_at"`
	CreatedByID uuid.UUID  `json:"created_by_id"`
	CreatedAt   time.Time  `json:"created_at"`
}

func AgentScheduleFromModel(schedule repository.AgentSchedule) AgentSchedule {
	return AgentSchedule{
		ID:          schedule.ID,
		WorkspaceID: schedule.WorkspaceID,
		AgentID:     schedule.AgentID,
		Prompt:      schedule.Prompt,
		Schedule:    schedule.Schedule,
		Timezone:    schedule.Timezone,
		Enabled:     schedule.Enabled,
		LastRunAt:   optionalTime(schedule.LastRunAt),
		NextRunAt:   optionalTime(schedule.NextRunAt),
		CreatedByID: schedule.CreatedByID,
		CreatedAt:   schedule.CreatedAt.Time,
	}
}

func AgentSchedulesFromModels(schedules []repository.AgentSchedule) []AgentSchedule {
	out := make([]AgentSchedule, 0, len(schedules))
	for _, schedule := range schedules {
		out = append(out, AgentScheduleFromModel(schedule))
	}
	return out
}

// AgentAccountUsage is one credit account's balance.
type AgentAccountUsage struct {
	Limit     float64 `json:"limit"`
	Reserved  float64 `json:"reserved"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
}

func AgentAccountUsageFromModel(account repository.CreditAccount) AgentAccountUsage {
	remaining := account.Limit - account.Reserved - account.Used
	if remaining < 0 {
		remaining = 0
	}
	return AgentAccountUsage{Limit: account.Limit, Reserved: account.Reserved, Used: account.Used, Remaining: remaining}
}

// AgentUsageUser is one member's allowance in the usage report.
type AgentUsageUser struct {
	ID        uuid.UUID `json:"id"`
	UserID    *string   `json:"user_id"`
	Limit     float64   `json:"limit"`
	Reserved  float64   `json:"reserved"`
	Used      float64   `json:"used"`
	UserName  string    `json:"user_name"`
	UserEmail string    `json:"user_email"`
}

func AgentUsageUserFromRow(row repository.ListAllowanceAccountsForWorkspaceRow) AgentUsageUser {
	return AgentUsageUser{
		ID:        row.ID,
		UserID:    optionalUUID(row.UserID),
		Limit:     row.Limit,
		Reserved:  row.Reserved,
		Used:      row.Used,
		UserName:  row.UserName,
		UserEmail: row.UserEmail,
	}
}

func AgentUsageUsersFromRows(rows []repository.ListAllowanceAccountsForWorkspaceRow) []AgentUsageUser {
	out := make([]AgentUsageUser, 0, len(rows))
	for _, row := range rows {
		out = append(out, AgentUsageUserFromRow(row))
	}
	return out
}

// AgentUsageAgent is one agent's spend in the usage report.
type AgentUsageAgent struct {
	AgentID   *string `json:"agent_id"`
	AgentName string  `json:"agent_name"`
	Used      float64 `json:"used"`
}

func AgentUsageAgentFromRow(row repository.ListAgentUsageForWorkspaceRow) AgentUsageAgent {
	return AgentUsageAgent{AgentID: optionalUUID(row.AgentID), AgentName: row.AgentName, Used: row.Used}
}

func AgentUsageAgentsFromRows(rows []repository.ListAgentUsageForWorkspaceRow) []AgentUsageAgent {
	out := make([]AgentUsageAgent, 0, len(rows))
	for _, row := range rows {
		out = append(out, AgentUsageAgentFromRow(row))
	}
	return out
}

// AgentUsage is the credit usage report. The admin-only lists are pointers so
// non-admins get no keys at all while admins still get [] when empty.
type AgentUsage struct {
	PeriodStart  string             `json:"period_start"`
	ResetDate    string             `json:"reset_date"`
	Pool         AgentAccountUsage  `json:"pool"`
	MyAllowance  AgentAccountUsage  `json:"my_allowance"`
	Background   AgentAccountUsage  `json:"background"`
	Users        *[]AgentUsageUser  `json:"users,omitempty"`
	Agents       *[]AgentUsageAgent `json:"agents,omitempty"`
	TopConsumers *[]AgentUsageAgent `json:"top_consumers,omitempty"`
}

// WorkspaceAgentPolicy is the workspace agent policy document.
type WorkspaceAgentPolicy struct {
	WorkspaceID          uuid.UUID       `json:"workspace_id"`
	Enabled              bool            `json:"enabled"`
	ExternalPolicy       string          `json:"external_policy"`
	ForbiddenObjectTypes json.RawMessage `json:"forbidden_object_types"`
	ApprovalFloor        json.RawMessage `json:"approval_floor"`
	PoolLimit            float64         `json:"pool_limit"`
	PeriodStart          string          `json:"period_start"`
	BackgroundEnabled    bool            `json:"background_enabled"`
	BackgroundLimit      float64         `json:"background_limit"`
	UpdatedAt            *time.Time      `json:"updated_at,omitempty"`
}

func WorkspaceAgentPolicyFromModel(row repository.WorkspaceAgentPolicy) WorkspaceAgentPolicy {
	rawArray := func(raw []byte) json.RawMessage {
		if len(raw) == 0 {
			return json.RawMessage("[]")
		}
		return json.RawMessage(raw)
	}
	periodStart := ""
	if row.PeriodStart.Valid {
		periodStart = row.PeriodStart.Time.Format("2006-01-02")
	}
	res := WorkspaceAgentPolicy{
		WorkspaceID:          row.WorkspaceID,
		Enabled:              row.Enabled,
		ExternalPolicy:       row.ExternalPolicy,
		ForbiddenObjectTypes: rawArray(row.ForbiddenObjectTypes),
		ApprovalFloor:        rawArray(row.ApprovalFloor),
		PoolLimit:            row.PoolLimit,
		PeriodStart:          periodStart,
		BackgroundEnabled:    row.BackgroundEnabled,
		BackgroundLimit:      numericFloat64(row.BackgroundLimit),
	}
	if row.UpdatedAt.Valid {
		updated := row.UpdatedAt.Time
		res.UpdatedAt = &updated
	}
	return res
}

// AllowedExternalClient is one external OAuth client allowed in the workspace.
type AllowedExternalClient struct {
	ClientID        uuid.UUID `json:"client_id"`
	ClientName      string    `json:"client_name"`
	MaxScopes       []string  `json:"max_scopes"`
	RequireApproval bool      `json:"require_approval"`
	Status          string    `json:"status"`
}

func AllowedExternalClientFromRow(row repository.ListAllowedClientsRow) AllowedExternalClient {
	return AllowedExternalClient{
		ClientID:        row.ClientID,
		ClientName:      row.ClientName,
		MaxScopes:       stringListFromRaw(row.MaxScopes),
		RequireApproval: row.RequireApproval,
		Status:          row.ClientStatus,
	}
}

func AllowedExternalClientsFromRows(rows []repository.ListAllowedClientsRow) []AllowedExternalClient {
	out := make([]AllowedExternalClient, 0, len(rows))
	for _, row := range rows {
		out = append(out, AllowedExternalClientFromRow(row))
	}
	return out
}

// PendingExternalClient is one external OAuth client waiting for approval.
type PendingExternalClient struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	RedirectURIs []string  `json:"redirect_uris"`
	CreatedAt    string    `json:"created_at"`
}

func PendingExternalClientFromModel(client repository.OauthClient) PendingExternalClient {
	createdAt := ""
	if client.CreatedAt.Valid {
		createdAt = client.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
	}
	return PendingExternalClient{
		ID:           client.ID,
		Name:         client.Name,
		RedirectURIs: stringListFromRaw(client.RedirectUris),
		CreatedAt:    createdAt,
	}
}

func PendingExternalClientsFromModels(clients []repository.OauthClient) []PendingExternalClient {
	out := make([]PendingExternalClient, 0, len(clients))
	for _, client := range clients {
		out = append(out, PendingExternalClientFromModel(client))
	}
	return out
}

// ExternalClients is the external client settings page.
type ExternalClients struct {
	Allowed []AllowedExternalClient `json:"allowed"`
	Pending []PendingExternalClient `json:"pending"`
}

func ExternalClientsFromRows(allowed []repository.ListAllowedClientsRow, pending []repository.OauthClient) ExternalClients {
	return ExternalClients{
		Allowed: AllowedExternalClientsFromRows(allowed),
		Pending: PendingExternalClientsFromModels(pending),
	}
}

// AgentAllowanceUpdate is the answer of an allowance change.
type AgentAllowanceUpdate struct {
	UserID uuid.UUID `json:"user_id"`
	Limit  float64   `json:"limit"`
}

// AgentUndoRequested reports how many run actions were queued for undo.
type AgentUndoRequested struct {
	Requested int `json:"requested"`
}

// AgentScopeInput is one requested permission scope for an agent.
type AgentScopeInput struct {
	ObjectType string `json:"object_type"`
	Level      int32  `json:"level"`
}

// CreateAgentRequest is the request to create an agent.
type CreateAgentRequest struct {
	Name           string            `json:"name"`
	Avatar         string            `json:"avatar"`
	ApprovalPolicy string            `json:"approval_policy"`
	Scopes         []AgentScopeInput `json:"scopes"`
}

// UpdateAgentStatusRequest pauses, resumes or archives an agent.
type UpdateAgentStatusRequest struct {
	Status string `json:"status"`
}

// UpdateAgentScopesRequest replaces an agent's permission scopes.
type UpdateAgentScopesRequest struct {
	Scopes []AgentScopeInput `json:"scopes"`
}

// CreateScheduleRequest schedules a recurring agent prompt.
type CreateScheduleRequest struct {
	Prompt   string `json:"prompt"`
	Schedule string `json:"schedule"`
	Timezone string `json:"timezone"`
}

// CreateAgentRunRequest starts one agent run.
type CreateAgentRunRequest struct {
	Prompt string `json:"prompt"`
}

// UpdateAllowanceRequest sets a member's credit allowance.
type UpdateAllowanceRequest struct {
	UserID string  `json:"user_id"`
	Limit  float64 `json:"limit"`
}

// DecideApprovalRequest approves or rejects a pending agent action.
type DecideApprovalRequest struct {
	Decision string          `json:"decision"`
	Note     string          `json:"note"`
	Input    json.RawMessage `json:"input"`
}

// UpdateWorkspacePolicyRequest changes the workspace's agent policy.
type UpdateWorkspacePolicyRequest struct {
	Enabled              bool     `json:"enabled"`
	ExternalPolicy       string   `json:"external_policy"`
	ForbiddenObjectTypes []string `json:"forbidden_object_types"`
	ApprovalFloor        []string `json:"approval_floor"`
	PoolLimit            float64  `json:"pool_limit"`
	BackgroundEnabled    bool     `json:"background_enabled"`
	BackgroundLimit      float64  `json:"background_limit"`
}

// AllowClientRequest allows an external OAuth client in the workspace.
type AllowClientRequest struct {
	ClientID        string   `json:"client_id"`
	MaxScopes       []string `json:"max_scopes"`
	RequireApproval bool     `json:"require_approval"`
}

// ClientOnlyRequest identifies one external client.
type ClientOnlyRequest struct {
	ClientID string `json:"client_id"`
}

// ApprovePendingClientRequest approves a pending external client.
type ApprovePendingClientRequest struct {
	MaxScopes       []string `json:"max_scopes"`
	RequireApproval bool     `json:"require_approval"`
}
