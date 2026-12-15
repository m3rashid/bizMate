-- name: CreateTask :one
insert into tasks (
	id,
	workspace_id,
	project_id,
	parent_id,
	title,
	description,
	status,
	priority,
	due_date,
	source_type,
	source_id,
	created_by_id
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
returning *;

-- name: GetTaskByIdForUpdate :one
select * from tasks where id = $1 and workspace_id = $2 and deleted = false for update;

-- name: GetTaskById :one
select * from tasks where id = $1 and workspace_id = $2 and deleted = false;

-- name: ListTasks :many
select tasks.* from tasks
where tasks.workspace_id = sqlc.arg(workspace_id)::uuid
	and tasks.deleted = false
	and tasks.parent_id is null
	and (sqlc.narg('project_id')::uuid is null or tasks.project_id = sqlc.narg('project_id')::uuid)
	and (sqlc.narg('status')::text is null or tasks.status = sqlc.narg('status')::text)
	and (sqlc.narg('assignee_id')::uuid is null or exists (
		select 1 from task_assignees ta where ta.task_id = tasks.id and ta.user_id = sqlc.narg('assignee_id')::uuid
	))
	and (sqlc.narg('label_id')::uuid is null or exists (
		select 1 from task_label_relations tlr where tlr.task_id = tasks.id and tlr.label_id = sqlc.narg('label_id')::uuid
	))
	and (
		sqlc.narg('search')::text is null
		or tasks.title ilike '%' || sqlc.narg('search')::text || '%'
		or tasks.description ilike '%' || sqlc.narg('search')::text || '%'
	)
	and (sqlc.narg('due_from')::timestamptz is null or tasks.due_date >= sqlc.narg('due_from')::timestamptz)
	and (sqlc.narg('due_to')::timestamptz is null or tasks.due_date <= sqlc.narg('due_to')::timestamptz)
order by
	case tasks.status when 'in_progress' then 0 when 'todo' then 1 when 'done' then 2 else 3 end,
	tasks.priority desc,
	tasks.due_date asc nulls last,
	tasks.created_at desc
limit sqlc.arg('page_limit') offset sqlc.arg('page_offset');

-- name: CountTasks :one
select count(*) from tasks
where tasks.workspace_id = sqlc.arg(workspace_id)::uuid
	and tasks.deleted = false
	and tasks.parent_id is null
	and (sqlc.narg('project_id')::uuid is null or tasks.project_id = sqlc.narg('project_id')::uuid)
	and (sqlc.narg('status')::text is null or tasks.status = sqlc.narg('status')::text)
	and (sqlc.narg('assignee_id')::uuid is null or exists (
		select 1 from task_assignees ta where ta.task_id = tasks.id and ta.user_id = sqlc.narg('assignee_id')::uuid
	))
	and (sqlc.narg('label_id')::uuid is null or exists (
		select 1 from task_label_relations tlr where tlr.task_id = tasks.id and tlr.label_id = sqlc.narg('label_id')::uuid
	))
	and (
		sqlc.narg('search')::text is null
		or tasks.title ilike '%' || sqlc.narg('search')::text || '%'
		or tasks.description ilike '%' || sqlc.narg('search')::text || '%'
	)
	and (sqlc.narg('due_from')::timestamptz is null or tasks.due_date >= sqlc.narg('due_from')::timestamptz)
	and (sqlc.narg('due_to')::timestamptz is null or tasks.due_date <= sqlc.narg('due_to')::timestamptz);

-- name: UpdateTask :exec
update tasks set
	title = sqlc.arg(title),
	description = sqlc.arg(description),
	status = sqlc.arg(status),
	priority = sqlc.arg(priority),
	due_date = sqlc.arg(due_date),
	project_id = sqlc.arg(project_id),
	updated_by_id = sqlc.arg(updated_by_id),
	updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id) and deleted = false;

-- name: UpdateTaskStatus :execrows
update tasks set status = $3, updated_by_id = $4, updated_at = CURRENT_TIMESTAMP
where id = $1 and workspace_id = $2 and deleted = false;

-- name: DeleteTask :exec
update tasks set deleted = true, updated_at = CURRENT_TIMESTAMP where id = $1 and workspace_id = $2 and deleted = false;

-- name: ListSubtasks :many
select * from tasks where parent_id = $1 and workspace_id = $2 and deleted = false order by created_at asc;

-- name: ListTasksDueBetween :many
select * from tasks
where workspace_id = $1 and deleted = false and status not in ('done', 'canceled')
	and due_date >= $2 and due_date < $3
order by due_date asc;

-- name: ListTasksDueForReminder :many
select * from tasks
where deleted = false and status not in ('done', 'canceled')
	and due_date is not null and due_date < $1
order by due_date asc;

-- name: ClaimTaskReminder :execrows
insert into task_reminder_log (task_id, user_id, kind) values ($1, $2, $3)
on conflict (task_id, user_id, kind) do nothing;

-- name: DeleteTaskReminders :exec
delete from task_reminder_log where task_id = $1;

-- name: CountOpenTasksAssignedToUser :one
select count(*) from tasks t
join task_assignees ta on ta.task_id = t.id
where t.workspace_id = $1 and ta.user_id = $2 and t.deleted = false and t.status not in ('done', 'canceled');

-- name: ListTasksAssignedToUserDueBetween :many
select t.* from tasks t
join task_assignees ta on ta.task_id = t.id
where t.workspace_id = $1 and ta.user_id = $2 and t.deleted = false
	and t.status not in ('done', 'canceled')
	and t.due_date >= $3 and t.due_date < $4
order by t.due_date asc;

-- name: AddTaskAssignee :execrows
insert into task_assignees (task_id, user_id, workspace_id)
select $1, $2, $3
where exists (
	select 1 from users_workspaces_relation
	where user_id = $2 and workspace_id = $3 and deleted = false
)
on conflict (task_id, user_id) do nothing;

-- name: RemoveTaskAssignee :exec
delete from task_assignees where task_id = $1 and user_id = $2 and workspace_id = $3;

-- name: RemoveAllTaskAssignees :exec
delete from task_assignees where task_id = $1 and workspace_id = $2;

-- name: ListTaskAssignees :many
select u.id, u.name, u.email, u.avatar
from users u
	inner join task_assignees ta on ta.user_id = u.id
where ta.task_id = $1 and ta.workspace_id = $2 and u.deleted = false
order by u.name, u.id;

-- name: ListTaskAssigneesForTasks :many
select ta.task_id, u.id, u.name, u.email, u.avatar
from users u
	inner join task_assignees ta on ta.user_id = u.id
where ta.task_id = any(sqlc.arg(task_ids)::uuid[]) and ta.workspace_id = sqlc.arg(workspace_id) and u.deleted = false
order by u.name, u.id;

-- name: CountTasksByAssignee :many
select ta.user_id, count(*) from task_assignees ta
	inner join tasks t on t.id = ta.task_id
where ta.workspace_id = $1 and t.deleted = false and t.status not in ('done', 'canceled')
group by ta.user_id;

-- name: CreateTaskLabel :one
insert into task_labels (id, workspace_id, name, color) values ($1, $2, $3, $4)
on conflict (workspace_id, name) do update set color = excluded.color
returning *;

-- name: ListTaskLabels :many
select * from task_labels where workspace_id = $1 order by name asc;

-- name: DeleteTaskLabel :exec
delete from task_labels where id = $1 and workspace_id = $2;

-- name: AddTaskLabel :exec
insert into task_label_relations (task_id, label_id, workspace_id)
select $1, $2, $3
where exists (select 1 from task_labels where id = $2 and workspace_id = $3)
on conflict (task_id, label_id) do nothing;

-- name: RemoveTaskLabel :exec
delete from task_label_relations where task_id = $1 and label_id = $2 and workspace_id = $3;

-- name: RemoveAllTaskLabels :exec
delete from task_label_relations where task_id = $1 and workspace_id = $2;

-- name: ListTaskLabelsForTask :many
select tl.* from task_labels tl
	inner join task_label_relations tlr on tlr.label_id = tl.id
where tlr.task_id = $1 and tlr.workspace_id = $2
order by tl.name asc;

-- name: ListTaskLabelRelationsForWorkspace :many
select tlr.task_id, tl.id, tl.name, tl.color from task_label_relations tlr
	inner join task_labels tl on tl.id = tlr.label_id
where tlr.workspace_id = $1
order by tl.name asc;

-- name: CreateTaskChecklistItem :one
insert into task_checklist_items (id, task_id, workspace_id, text, done, position)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: UpdateTaskChecklistItem :exec
update task_checklist_items set text = $4, done = $5, position = $6
where id = $1 and task_id = $2 and workspace_id = $3;

-- name: DeleteTaskChecklistItem :exec
delete from task_checklist_items where id = $1 and task_id = $2 and workspace_id = $3;

-- name: ListTaskChecklistItems :many
select * from task_checklist_items where task_id = $1 and workspace_id = $2 order by position asc, created_at asc;

-- name: CreateTaskComment :one
insert into task_comments (id, task_id, workspace_id, body, created_by_id)
values ($1, $2, $3, $4, $5)
returning *;

-- name: ListTaskComments :many
select tc.*, u.name as user_name, u.avatar as user_avatar
from task_comments tc
	inner join users u on u.id = tc.created_by_id
where tc.task_id = $1 and tc.workspace_id = $2 and tc.deleted = false
order by tc.created_at asc, tc.id asc;

-- name: DeleteTaskComment :exec
update task_comments set deleted = true, updated_at = CURRENT_TIMESTAMP
where id = $1 and task_id = $2 and workspace_id = $3;

-- name: CreateTaskAttachment :one
insert into task_attachments (id, task_id, workspace_id, name, content_type, size, asset_id, created_by_id)
values ($1, $2, $3, $4, $5, $6, $7, $8)
returning *;

-- name: ListTaskAttachments :many
select * from task_attachments where task_id = $1 and workspace_id = $2 order by created_at asc;

-- name: GetTaskAttachment :one
select * from task_attachments where id = $1 and workspace_id = $2;

-- name: DeleteTaskAttachment :exec
delete from task_attachments where id = $1 and task_id = $2 and workspace_id = $3;

-- name: CreateTaskSavedView :one
insert into task_saved_views (id, workspace_id, user_id, name, filters)
values ($1, $2, $3, $4, $5)
returning *;

-- name: ListTaskSavedViews :many
select * from task_saved_views where user_id = $1 and workspace_id = $2 order by created_at asc;

-- name: DeleteTaskSavedView :exec
delete from task_saved_views where id = $1 and user_id = $2 and workspace_id = $3;

-- name: BulkUpdateTaskStatus :execrows
update tasks set status = $3, updated_by_id = $4, updated_at = CURRENT_TIMESTAMP
where id = any($1::uuid[]) and workspace_id = $2 and deleted = false;

-- name: BulkUpdateTaskPriority :execrows
update tasks set priority = $3, updated_by_id = $4, updated_at = CURRENT_TIMESTAMP
where id = any($1::uuid[]) and workspace_id = $2 and deleted = false;

-- name: BulkUpdateTaskProject :execrows
update tasks set project_id = $3, updated_by_id = $4, updated_at = CURRENT_TIMESTAMP
where id = any($1::uuid[]) and workspace_id = $2 and deleted = false;

-- name: BulkDeleteTasks :execrows
update tasks set deleted = true, updated_at = CURRENT_TIMESTAMP
where id = any($1::uuid[]) and workspace_id = $2 and deleted = false;

-- name: CountOverdueTasksAssignedToUser :one
select count(*) from tasks t
join task_assignees ta on ta.task_id = t.id
where t.workspace_id = $1 and ta.user_id = $2 and t.deleted = false
	and t.status not in ('done', 'canceled')
	and t.due_date is not null and t.due_date < $3;
