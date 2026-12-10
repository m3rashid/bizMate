-- name: CreateWorkflow :one
insert into workflows (
	id,
	workspace_id,
	name,
	description,
	enabled,
	trigger_type,
	trigger_config,
	conditions,
	actions,
	created_by_id
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
returning *;

-- name: GetWorkflowById :one
select * from workflows where id = $1 and workspace_id = $2 and deleted = false;

-- name: ListWorkflows :many
select * from workflows
where workspace_id = sqlc.arg(workspace_id)::uuid
	and deleted = false
	and (sqlc.narg('enabled')::boolean is null or enabled = sqlc.narg('enabled')::boolean)
	and (sqlc.narg('trigger_type')::text is null or trigger_type = sqlc.narg('trigger_type')::text)
	and (
		sqlc.narg('search')::text is null
		or name ilike '%' || sqlc.narg('search')::text || '%'
		or description ilike '%' || sqlc.narg('search')::text || '%'
	)
order by created_at desc
limit sqlc.arg('page_limit') offset sqlc.arg('page_offset');

-- name: CountWorkflows :one
select count(*) from workflows
where workspace_id = sqlc.arg(workspace_id)::uuid
	and deleted = false
	and (sqlc.narg('enabled')::boolean is null or enabled = sqlc.narg('enabled')::boolean)
	and (sqlc.narg('trigger_type')::text is null or trigger_type = sqlc.narg('trigger_type')::text)
	and (
		sqlc.narg('search')::text is null
		or name ilike '%' || sqlc.narg('search')::text || '%'
		or description ilike '%' || sqlc.narg('search')::text || '%'
	);

-- name: UpdateWorkflow :exec
update workflows set
	name = sqlc.arg(name),
	description = sqlc.arg(description),
	enabled = sqlc.arg(enabled),
	trigger_type = sqlc.arg(trigger_type),
	trigger_config = sqlc.arg(trigger_config),
	conditions = sqlc.arg(conditions),
	actions = sqlc.arg(actions),
	updated_by_id = sqlc.arg(updated_by_id),
	updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id) and deleted = false;

-- name: DeleteWorkflow :exec
update workflows set deleted = true, updated_at = CURRENT_TIMESTAMP
where id = $1 and workspace_id = $2 and deleted = false;

-- name: ListEnabledWorkflowsByTrigger :many
select * from workflows
where workspace_id = $1 and trigger_type = $2 and enabled = true and deleted = false
order by created_at asc;

-- name: ListDueScheduledWorkflows :many
select * from workflows
where trigger_type = 'schedule' and enabled = true and deleted = false
	and (
		last_run_at is null
		or last_run_at + make_interval(mins => greatest(coalesce((trigger_config->>'interval_minutes')::int, 60), 5)) <= now()
	)
order by created_at asc
limit 100;

-- name: RecordWorkflowRun :exec
update workflows set run_count = run_count + 1, last_run_at = CURRENT_TIMESTAMP
where id = $1 and workspace_id = $2;

-- name: SetWorkflowLastRunStatus :exec
update workflows set last_run_status = sqlc.arg(last_run_status), last_run_error = sqlc.narg(last_run_error)
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id);

-- name: CreateWorkflowRun :many
insert into workflow_runs (
	id,
	workflow_id,
	workspace_id,
	status,
	trigger_type,
	trigger_payload,
	idempotency_key,
	actions_snapshot,
	conditions_matched,
	depth,
	retry_of
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
on conflict do nothing
returning *;

-- name: GetWorkflowRunById :one
select * from workflow_runs where id = $1 and workspace_id = $2;

-- name: ListWorkflowRuns :many
select workflow_runs.*, workflows.name as workflow_name
from workflow_runs
join workflows on workflows.id = workflow_runs.workflow_id
where workflow_runs.workspace_id = sqlc.arg(workspace_id)::uuid
	and (sqlc.narg('workflow_id')::uuid is null or workflow_runs.workflow_id = sqlc.narg('workflow_id')::uuid)
	and (sqlc.narg('status')::text is null or workflow_runs.status = sqlc.narg('status')::text)
order by workflow_runs.created_at desc
limit sqlc.arg('page_limit') offset sqlc.arg('page_offset');

-- name: CountWorkflowRuns :one
select count(*) from workflow_runs
where workspace_id = sqlc.arg(workspace_id)::uuid
	and (sqlc.narg('workflow_id')::uuid is null or workflow_id = sqlc.narg('workflow_id')::uuid)
	and (sqlc.narg('status')::text is null or status = sqlc.narg('status')::text);

-- name: CountWorkflowRunsSince :one
select count(*) from workflow_runs where workflow_id = $1 and created_at >= $2;

-- name: UpdateWorkflowRun :exec
update workflow_runs set
	status = sqlc.arg(status),
	action_log = sqlc.arg(action_log),
	next_action_index = sqlc.arg(next_action_index),
	conditions_matched = sqlc.arg(conditions_matched),
	error = sqlc.arg(error),
	started_at = sqlc.arg(started_at),
	resume_at = sqlc.arg(resume_at),
	finished_at = sqlc.arg(finished_at)
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id);

-- name: UpdateWorkflowRunActions :exec
update workflow_runs set actions_snapshot = sqlc.arg(actions_snapshot), next_action_index = sqlc.arg(next_action_index)
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id);

-- name: ListDueWorkflowRuns :many
select * from workflow_runs
where status = 'waiting' and resume_at is not null and resume_at <= now()
order by resume_at asc
limit 50;
