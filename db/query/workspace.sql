-- name: GetCurrentUserWorkspaces :many
select * from workspaces 
	where deleted = false and 
	id in (
		select workspace_id from users_workspaces_relation 
		where user_id = $1 and deleted = false
	);

-- name: CreateWorkspace :one
insert into workspaces (
	id,
	name,
	color,
	description,
	created_by_id
) values ($1, $2, $3, $4, $5) returning *;

-- name: AddUserToWorkspace :exec
insert into users_workspaces_relation (
	user_id,
	workspace_id,
	deleted
) values ($1, $2, false)
on conflict (user_id, workspace_id) do update set deleted = false;

-- name: RemoveUserFromWorkspace :exec
update users_workspaces_relation 
	set deleted = true 
	where user_id = $1 and workspace_id = $2;

-- name: GetWorkspaceById :one
select * from workspaces where id = $1 and deleted = false;

-- name: IsUserWorkspaceMember :one
select exists(
	select 1 from users_workspaces_relation
	inner join users on users.id = users_workspaces_relation.user_id
	where users_workspaces_relation.user_id = $1 and users_workspaces_relation.workspace_id = $2
		and users_workspaces_relation.deleted = false and users.deleted = false
);

-- name: ListWorkspaceMembers :many
select distinct users.id, users.name
from users
	inner join users_workspaces_relation on users.id = users_workspaces_relation.user_id
where users_workspaces_relation.workspace_id = $1
	and users_workspaces_relation.deleted = false
	and users.deleted = false
order by users.name, users.id;

-- name: UpdateWorkspace :one
update workspaces set name = $2, color = $3, description = $4
where id = $1 and deleted = false returning *;

-- name: SoftDeleteWorkspace :execrows
update workspaces set deleted = true where id = $1 and deleted = false;

-- name: TransferWorkspaceOwnership :execrows
update workspaces set created_by_id = $2 where id = $1 and deleted = false;

-- name: CountWorkspacesOwnedByUser :one
select count(*) from workspaces where created_by_id = $1 and deleted = false;

-- name: RemoveAllUsersFromWorkspace :exec
update users_workspaces_relation set deleted = true where workspace_id = $1;

-- name: DeleteWorkspaceInvites :exec
delete from workspace_invites where workspace_id = $1;

-- name: GetWorkspaceMemberByEmail :one
select users.id from users
	inner join users_workspaces_relation on users.id = users_workspaces_relation.user_id
where lower(users.email) = lower($1)
	and users_workspaces_relation.workspace_id = $2
	and users_workspaces_relation.deleted = false
	and users.deleted = false;
