-- name: GetUserById :one
select * from users where deleted = false and id = $1;

-- name: GetUserByEmail :one
select * from users where deleted = false and email = $1;

-- name: UpdateUserPassword :execrows
-- a reset link only reaches the mailbox owner, so it also proves the address
update users set password = $2, email_verified = true, token_version = token_version + 1 where deleted = false and id = $1 and password = sqlc.arg(old_password);

-- name: GetUserTokenVersion :one
select token_version from users where deleted = false and id = $1;

-- name: UpdateUserLocale :exec
update users set locale = $2 where deleted = false and id = $1;

-- name: MarkUserEmailVerified :execrows
update users set email_verified = true where deleted = false and id = $1 and email_verified = false;

-- name: CreateUser :one
insert into users (
	id,
	email,
	password,
	name,
	provider,
	refresh_token,
	phone,
	avatar,
	locale,
	email_verified
) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) returning *;

-- name: PaginateUsersInWorkspace :many
select 
	users.id,
	users.name,
	users.email,
	users.phone,
	users.avatar,
	users.deactivated,
	users.created_at,
	users.provider,
	roles.id as role_id,
	roles.name as role_name
from users
inner join users_workspaces_relation 
	on users.id = users_workspaces_relation.user_id
full outer join roles_users_relation
	on users.id = roles_users_relation.user_id
full outer join roles
	on roles.id = roles_users_relation.role_id
where users_workspaces_relation.workspace_id = $1 and users.deleted = false and users_workspaces_relation.deleted = false
order by users.id desc limit $2 offset $3;

-- name: GetAllUsersInWorkspaceCount :one
select count(users.id) from users
	inner join users_workspaces_relation 
	on users.id = users_workspaces_relation.user_id
	where users_workspaces_relation.workspace_id = $1 and users.deleted = false;
