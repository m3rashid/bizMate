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
