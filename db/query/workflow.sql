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
	graph,
	created_by_id
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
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
	graph = sqlc.arg(graph),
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

-- name: ListEnabledScheduledWorkflows :many
select * from workflows
where trigger_type = 'schedule' and enabled = true and deleted = false
order by created_at asc
limit 500;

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
	retry_of,
	source_type,
	source_id,
	graph_snapshot
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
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
	retry_attempt = sqlc.arg(retry_attempt),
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

-- name: ClaimWorkflowRun :one
-- the single point that makes an at-least-once queue safe: only one worker can
-- move a run out of queued (or a due waiting run) and execute it. A running run
-- whose worker died is reclaimed after 15 minutes, past the run time cap.
update workflow_runs set
	status = 'running',
	claimed_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
	and cancel_requested_at is null
	and (
		status = 'queued'
		or (status = 'waiting' and resume_at <= now())
		or (status = 'running' and claimed_at <= now() - interval '15 minutes')
	)
returning *;

-- name: RequestCancelWorkflowRun :exec
update workflow_runs set
	cancel_requested_at = CURRENT_TIMESTAMP,
	status = case when status in ('queued', 'waiting') then 'canceled' else status end
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
	and status in ('queued', 'running', 'waiting');

-- name: ListStaleQueuedWorkflowRuns :many
-- runs whose queue message was lost between the run insert and the send
select * from workflow_runs
where status = 'queued' and created_at <= now() - interval '60 seconds'
order by created_at asc
limit 100;

-- name: FailWorkflowRun :exec
update workflow_runs set
	status = 'failed',
	error = sqlc.arg(error),
	finished_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
	and status in ('queued', 'running', 'waiting');

-- name: TouchWorkflowRun :exec
-- the worker's heartbeat keeps a live run from being reclaimed by a duplicate
-- message; a crashed worker stops touching and the claim takes the run back
update workflow_runs set claimed_at = CURRENT_TIMESTAMP
where id = $1 and workspace_id = $2 and status = 'running';

-- name: CreateWorkflowRunNode :exec
insert into workflow_run_nodes (run_id, node_id) values ($1, $2)
on conflict do nothing;

-- name: GetWorkflowRunNode :one
select * from workflow_run_nodes where run_id = $1 and node_id = $2;

-- name: ListWorkflowRunNodes :many
select * from workflow_run_nodes where run_id = $1 order by node_id;

-- name: ClaimWorkflowRunNode :one
-- one message per node: only the worker that flips queued to running executes it.
-- A running node older than the reclaim window is taken over: the worker that
-- claimed it is gone, and its redelivered message would otherwise be dropped.
update workflow_run_nodes set
	status = 'running',
	attempt = attempt + 1,
	started_at = COALESCE(started_at, CURRENT_TIMESTAMP)
where run_id = sqlc.arg(run_id) and node_id = sqlc.arg(node_id)
	and (
		status = 'queued'
		or (status = 'running' and started_at <= CURRENT_TIMESTAMP - interval '15 minutes')
	)
returning *;

-- name: RevertQueuedWorkflowRunNode :exec
update workflow_run_nodes set status = 'pending'
where run_id = $1 and node_id = $2 and status = 'queued';

-- name: QueueWorkflowRunNode :one
update workflow_run_nodes set status = 'queued'
where run_id = sqlc.arg(run_id) and node_id = sqlc.arg(node_id) and status = 'pending'
returning *;

-- name: QueueWaitingWorkflowRunNode :one
update workflow_run_nodes set status = 'queued'
where run_id = sqlc.arg(run_id) and node_id = sqlc.arg(node_id) and status = 'waiting' and resume_at <= now()
returning *;

-- name: WaitWorkflowRunNode :exec
update workflow_run_nodes set status = 'waiting', resume_at = sqlc.arg(resume_at), finished_at = null
where run_id = sqlc.arg(run_id) and node_id = sqlc.arg(node_id);

-- name: FinishWorkflowRunNode :exec
update workflow_run_nodes set
	status = sqlc.arg(status),
	output = sqlc.narg(output),
	error = sqlc.narg(error),
	finished_at = CURRENT_TIMESTAMP
where run_id = sqlc.arg(run_id) and node_id = sqlc.arg(node_id);

-- name: CancelWorkflowRunNodes :exec
update workflow_run_nodes set status = 'canceled', finished_at = CURRENT_TIMESTAMP
where run_id = $1 and status in ('pending', 'queued', 'waiting');

-- name: ResetWorkflowRunNode :one
update workflow_run_nodes set
	status = 'queued',
	attempt = 0,
	output = null,
	error = null,
	started_at = null,
	finished_at = null,
	resume_at = null
where run_id = sqlc.arg(run_id) and node_id = sqlc.arg(node_id)
	and status in ('failed', 'skipped', 'canceled')
returning *;

-- name: ReopenWorkflowRun :exec
update workflow_runs set status = 'running', error = null, finished_at = null
where id = $1 and workspace_id = $2 and status in ('failed', 'skipped', 'canceled');

-- name: SkipPendingWorkflowRunNodes :exec
-- no active node can make these ready anymore
update workflow_run_nodes set status = 'skipped', finished_at = CURRENT_TIMESTAMP
where run_id = $1 and status = 'pending';

-- name: ListDueWorkflowRunNodes :many
select n.run_id, n.node_id, r.workspace_id
from workflow_run_nodes n
join workflow_runs r on r.id = n.run_id
where n.status = 'waiting' and n.resume_at is not null and n.resume_at <= now()
order by n.resume_at asc
limit 50;

-- name: SetWorkflowRunStatus :exec
update workflow_runs set
	status = sqlc.arg(status),
	error = sqlc.narg(error),
	finished_at = case when sqlc.arg(finished)::boolean then CURRENT_TIMESTAMP else finished_at end
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
	-- a finished run is never resurrected by a stale concurrent writer
	and (status not in ('success', 'failed', 'skipped', 'canceled') or status = sqlc.arg(status));

-- name: FinalizeWorkflowRunIfIdle :one
-- atomically finalizes only when no node can still make progress: a successor
-- queued between the caller's read and this write makes it refuse instead of
-- marking the run done underneath it
update workflow_runs set
	status = sqlc.arg(status),
	error = sqlc.narg(error),
	finished_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
	and status not in ('success', 'failed', 'skipped', 'canceled')
	and not exists (
		select 1 from workflow_run_nodes
		where run_id = sqlc.arg(id) and status in ('queued', 'running', 'waiting')
	)
returning *;

-- name: SetWorkflowRunResumeAt :exec
-- parks a run whose only live nodes are waiting, so the scheduler resumes it
update workflow_runs set resume_at = sqlc.arg(resume_at), status = 'waiting'
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
	and status not in ('success', 'failed', 'skipped', 'canceled');

-- name: MarkWorkflowRunOutcomeRecorded :one
update workflow_runs set outcome_recorded = true
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id) and outcome_recorded = false
returning id;

-- name: RecordWorkflowRunOutcome :one
update workflows set
	consecutive_failures = case when sqlc.arg(failed)::boolean then consecutive_failures + 1 else 0 end
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id)
returning consecutive_failures;

-- name: GetWorkflowRunAnalytics :many
select
	workflow_id,
	count(*)::bigint as total_runs,
	count(*) filter (where status = 'success')::bigint as succeeded,
	count(*) filter (where status = 'failed')::bigint as failed,
	count(*) filter (where status = 'canceled')::bigint as canceled,
	coalesce(avg(extract(epoch from (finished_at - started_at))) filter (where finished_at is not null and started_at is not null), 0)::double precision as avg_seconds
from workflow_runs
where workspace_id = sqlc.arg(workspace_id)::uuid
	and (sqlc.narg('workflow_id')::uuid is null or workflow_id = sqlc.narg('workflow_id')::uuid)
group by workflow_id;

-- name: GetWorkflowFailureReasons :many
select workflow_id, error, count(*)::bigint as failures
from workflow_runs
where workspace_id = sqlc.arg(workspace_id)::uuid
	and status = 'failed' and error is not null
	and (sqlc.narg('workflow_id')::uuid is null or workflow_id = sqlc.narg('workflow_id')::uuid)
group by workflow_id, error
order by failures desc
limit 100;

-- name: SaveWorkflowDraft :exec
update workflows set
	draft = sqlc.arg(draft),
	updated_by_id = sqlc.arg(updated_by_id),
	updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id) and deleted = false;

-- name: ClearWorkflowDraft :exec
update workflows set draft = '{}'::jsonb where id = $1 and workspace_id = $2;

-- name: CreateWorkflowVersion :one
insert into workflow_versions (id, workflow_id, workspace_id, definition, created_by_id)
values ($1, $2, $3, $4, $5)
returning *;

-- name: ListWorkflowVersions :many
select * from workflow_versions
where workflow_id = $1 and workspace_id = $2
order by created_at desc
limit 50;

-- name: GetWorkflowVersion :one
select * from workflow_versions where id = $1 and workspace_id = $2;
