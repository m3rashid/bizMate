-- name: CreateRole :exec
insert into roles (
	id,
	name,
	description,
	permissions,
	workspace_id,
	created_by_id
) values ($1, $2, $3, $4, $5, $6);

-- name: GetRoleById :one
select * from roles where id = $1 and workspace_id = $2;

-- name: GetRoleByName :one
select * from roles where workspace_id = $1 and name = $2;

-- name: GetAllRolesByWorkspaceId :many
select * from roles where workspace_id = $1 order by id desc;

-- name: GetRolesByWorkspaceIdCount :one
select count(id) from roles where workspace_id = $1;

-- name: UpdateRole :exec
update roles set
	name = $2,
	description = $3,
	permissions = $4
where id = $1 and workspace_id = $5;

-- name: DeleteRole :exec
delete from roles where id = $1 and workspace_id = $2;

-- name: RemoveAllUsersFromRole :exec
delete from roles_users_relation where role_id = $1 and workspace_id = $2;

-- name: AddUserToRole :execrows
insert into roles_users_relation (
	role_id,
	user_id,
	workspace_id
)
select $1, $2, $3
where exists (
	select 1 from roles where id = $1 and workspace_id = $3
)
and exists (
	select 1 from users_workspaces_relation
	where user_id = $2 and workspace_id = $3 and deleted = false
	for update
);

-- name: RemoveUserFromRole :exec
delete from roles_users_relation where role_id = $1 and user_id = $2 and workspace_id = $3;

-- name: GetRoleUsers :many
select * from roles_users_relation where role_id = $1 and workspace_id = $2;

-- name: GetRolesByUserId :many
select * from roles where id in (select role_id from roles_users_relation r where r.user_id = $1 and r.workspace_id = $2);

-- name: RemoveUserFromAllRoles :exec
delete from roles_users_relation where user_id = $1 and workspace_id = $2;
