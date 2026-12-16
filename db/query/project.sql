-- name: CreateProject :one
insert into projects (id, workspace_id, name, description, status, target_date, created_by_id)
values ($1, $2, $3, $4, $5, $6, $7)
returning *;

-- name: GetProjectById :one
select * from projects where id = $1 and workspace_id = $2 and deleted = false;

-- name: ListProjects :many
select * from projects
where projects.workspace_id = sqlc.arg(workspace_id)::uuid
	and projects.deleted = false
	and (sqlc.narg('status')::text is null or projects.status = sqlc.narg('status')::text)
	and (
		sqlc.narg('search')::text is null
		or projects.name ilike '%' || sqlc.narg('search')::text || '%'
		or projects.description ilike '%' || sqlc.narg('search')::text || '%'
	)
order by projects.created_at desc
limit sqlc.arg('page_limit') offset sqlc.arg('page_offset');

-- name: CountProjects :one
select count(*) from projects
where projects.workspace_id = sqlc.arg(workspace_id)::uuid
	and projects.deleted = false
	and (sqlc.narg('status')::text is null or projects.status = sqlc.narg('status')::text)
	and (
		sqlc.narg('search')::text is null
		or projects.name ilike '%' || sqlc.narg('search')::text || '%'
		or projects.description ilike '%' || sqlc.narg('search')::text || '%'
	);

-- name: UpdateProject :exec
update projects set
	name = sqlc.arg(name),
	description = sqlc.arg(description),
	status = sqlc.arg(status),
	target_date = sqlc.arg(target_date),
	updated_by_id = sqlc.arg(updated_by_id),
	updated_at = CURRENT_TIMESTAMP
where id = sqlc.arg(id) and workspace_id = sqlc.arg(workspace_id) and deleted = false;

-- name: DeleteProject :exec
update projects set deleted = true, updated_at = CURRENT_TIMESTAMP where id = $1 and workspace_id = $2 and deleted = false;

-- name: UnassignProjectFromTasks :exec
update tasks set project_id = null, updated_at = CURRENT_TIMESTAMP
where project_id = $1 and workspace_id = $2 and deleted = false;

-- name: AddProjectMember :exec
-- a removed member keeps a soft-deleted workspace relation, so the FK alone
-- would let them back in: require an active membership
insert into project_members (project_id, user_id, workspace_id)
select $1, $2, $3
where exists (
	select 1 from users_workspaces_relation
	where user_id = $2 and workspace_id = $3 and deleted = false
)
on conflict (project_id, user_id) do nothing;

-- name: RemoveAllProjectMembers :exec
delete from project_members where project_id = $1 and workspace_id = $2;

-- name: RemoveUserFromAllProjects :exec
delete from project_members where user_id = $1 and workspace_id = $2;

-- name: ListProjectMembers :many
select u.id, u.name, u.email, u.avatar
from users u
	inner join project_members pm on pm.user_id = u.id
where pm.project_id = $1 and pm.workspace_id = $2 and u.deleted = false
	and exists (
		select 1 from users_workspaces_relation uwr
		where uwr.user_id = pm.user_id and uwr.workspace_id = pm.workspace_id and uwr.deleted = false
	)
order by u.name, u.id;

-- name: ListProjectTaskStats :many
-- counts what the project task list shows: top-level work that still needs doing
select project_id, status, count(*) as count
from tasks
where tasks.workspace_id = sqlc.arg(workspace_id)::uuid
	and tasks.deleted = false
	and tasks.parent_id is null
	and tasks.status <> 'canceled'
	and tasks.project_id = any(sqlc.arg(project_ids)::uuid[])
group by project_id, status;
