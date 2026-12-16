-- name: CreateAgentRun :one
insert into agent_runs (id, agent_id, workspace_id, owner_id, trigger, prompt)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: GetAgentRun :one
select * from agent_runs where id = $1;

-- name: GetAgentRunForWorkspace :one
select * from agent_runs where id = $1 and workspace_id = $2;

-- name: ListAgentRuns :many
select * from agent_runs
where agent_id = $1
order by created_at desc
limit $2 offset $3;

-- name: ClaimAgentRun :one
-- a run with an approved or executing action is resumed by the approval path,
-- never re-executed from its original prompt by a stale queue message
update agent_runs set status = 'running', updated_at = now()
where agent_runs.id = $1 and agent_runs.status = 'queued'
  and not exists (
    select 1 from agent_actions where agent_actions.run_id = agent_runs.id and agent_actions.status in ('approved', 'executing')
  )
returning *;

-- name: ClaimAgentRunForResume :one
update agent_runs set status = 'running', updated_at = now()
where id = $1 and status = 'queued'
returning *;

-- name: UpdateAgentRunStatus :one
update agent_runs
set status = $2, error_code = $3, updated_at = now()
where id = $1 and status = $4
returning *;

-- name: AddAgentRunCredits :one
update agent_runs
set credits_reserved = credits_reserved + $2,
    credits_settled = credits_settled + $3,
    updated_at = now()
where id = $1
returning *;

-- name: CancelAgentRun :one
update agent_runs set status = 'canceled', updated_at = now()
where id = $1 and status in ('queued', 'running', 'waiting_approval')
returning *;

-- name: ListExpiredAgentRuns :many
select * from agent_runs
where status in ('success', 'failed', 'canceled')
  and updated_at < $1
limit $2;

-- reconciler: queued work whose queue message was lost
-- name: ListStaleQueuedAgentRuns :many
select id from agent_runs
where status = 'queued' and updated_at < $1
order by updated_at
limit $2;

-- name: ListStaleApprovedAgentActions :many
select a.id from agent_actions a
join agent_runs r on r.id = a.run_id
where a.status = 'approved' and r.status = 'queued' and r.updated_at < $1
order by r.updated_at
limit $2;

-- reaper: work that died mid-flight (crash, lost worker)
-- name: FailStaleAgentActions :exec
update agent_actions a set status = 'failed', executed_at = now()
from agent_runs r
where a.run_id = r.id and a.status = 'executing'
  and (r.status in ('failed', 'canceled') or r.updated_at < $1);

-- name: FailStaleAgentRuns :many
update agent_runs set status = 'failed', error_code = 'run_timeout', updated_at = now()
where status = 'running' and updated_at < $1
returning id, workspace_id, agent_id, owner_id;

-- name: AppendAgentRunEvent :one
insert into agent_run_events (run_id, seq, type, payload)
values ($1, (select coalesce(max(seq), 0) + 1 from agent_run_events where run_id = $1), $2, $3)
returning *;

-- name: ListAgentRunEventsAfter :many
select * from agent_run_events
where run_id = $1 and seq > $2
order by seq;

-- name: NotifyAgentRun :exec
select pg_notify('agent_run', $1::text);
