-- name: CreateAgent :one
insert into agents (id, workspace_id, owner_id, kind, name, avatar, approval_policy)
values ($1, $2, $3, $4, $5, $6, $7)
returning *;

-- name: GetAgentById :one
select * from agents where id = $1;

-- name: GetAgentForOwner :one
select * from agents
where id = $1 and owner_id = $2 and workspace_id = $3 and status <> 'archived';

-- name: ListAgentsByOwner :many
select * from agents
where workspace_id = $1 and owner_id = $2 and status <> 'archived'
order by created_at;

-- name: ListAgentsByWorkspace :many
select * from agents
where workspace_id = $1 and status <> 'archived'
order by created_at;

-- name: UpdateAgentStatus :one
update agents set status = $3, updated_at = now()
where id = $1 and workspace_id = $2
returning *;

-- name: PauseAllAgentsInWorkspace :exec
update agents set status = 'paused', updated_at = now()
where workspace_id = $1 and status = 'active';

-- name: UpdateAgentApprovalPolicy :one
update agents set approval_policy = $3, updated_at = now()
where id = $1 and workspace_id = $2
returning *;

-- name: AddAgentScope :exec
insert into agent_scopes (agent_id, object_type, level)
values ($1, $2, $3)
on conflict (agent_id, object_type) do update set level = excluded.level;

-- name: DeleteAgentScopes :exec
delete from agent_scopes where agent_id = $1;

-- name: ListAgentScopes :many
select * from agent_scopes where agent_id = $1 order by object_type;

-- name: UpsertWorkspaceAgentPolicy :one
insert into workspace_agent_policies
  (workspace_id, enabled, external_policy, forbidden_object_types, approval_floor, pool_limit, period_start, background_enabled, background_limit, updated_at)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
on conflict (workspace_id) do update set
  enabled = excluded.enabled,
  external_policy = excluded.external_policy,
  forbidden_object_types = excluded.forbidden_object_types,
  approval_floor = excluded.approval_floor,
  pool_limit = excluded.pool_limit,
  period_start = excluded.period_start,
  background_enabled = excluded.background_enabled,
  background_limit = excluded.background_limit,
  updated_at = now()
returning *;

-- name: GetWorkspaceAgentPolicy :one
select * from workspace_agent_policies where workspace_id = $1;

-- name: CancelPendingApprovalsForAgent :exec
with canceled as (
  update approval_requests set status = 'canceled', decided_at = now()
  where status = 'pending'
    and action_id in (
      select a.id from agent_actions a join agent_runs r on r.id = a.run_id where r.agent_id = $1
    )
  returning action_id
)
update agent_actions set status = 'failed'
where id in (select action_id from canceled) and status in ('pending_approval', 'approved');

-- name: CancelWaitingRunsForAgent :exec
update agent_runs set status = 'canceled', error_code = 'agent_paused'
where agent_id = $1 and status in ('queued', 'waiting_approval');
