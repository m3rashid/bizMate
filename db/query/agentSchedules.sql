-- name: CreateAgentSchedule :one
insert into agent_schedules (id, workspace_id, agent_id, prompt, schedule, timezone, next_run_at, created_by_id)
values ($1, $2, $3, $4, $5, $6, $7, $8)
returning *;

-- name: ListAgentSchedulesForAgent :many
select * from agent_schedules where agent_id = $1 order by created_at desc;

-- name: ListDueAgentSchedules :many
select * from agent_schedules
where enabled and next_run_at <= $1
order by next_run_at
limit $2;

-- name: MarkAgentScheduleRun :one
update agent_schedules
set last_run_at = $2, next_run_at = $3
where id = $1
returning *;

-- name: ClaimAgentScheduleRun :one
update agent_schedules
set last_run_at = $2, next_run_at = $3
where id = $1 and next_run_at = $4 and enabled
returning *;

-- name: DeleteAgentSchedule :exec
delete from agent_schedules where id = $1 and agent_id = $2;

-- name: DisableAllAgentSchedulesInWorkspace :exec
update agent_schedules set enabled = false where workspace_id = $1 and enabled;
