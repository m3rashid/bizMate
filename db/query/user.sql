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
select distinct on (users.id)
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
left join roles_users_relation
	on users.id = roles_users_relation.user_id and roles_users_relation.workspace_id = users_workspaces_relation.workspace_id
left join roles
	on roles.id = roles_users_relation.role_id
where users_workspaces_relation.workspace_id = $1 and users.deleted = false and users_workspaces_relation.deleted = false
	and (sqlc.narg('search')::text is null or users.name ilike '%' || sqlc.narg('search') || '%' or users.email ilike '%' || sqlc.narg('search') || '%')
order by users.id desc, roles.id desc limit $2 offset $3;

-- name: GetAllUsersInWorkspaceCount :one
select count(distinct users.id) from users
	inner join users_workspaces_relation 
	on users.id = users_workspaces_relation.user_id
	where users_workspaces_relation.workspace_id = $1 and users.deleted = false and users_workspaces_relation.deleted = false
	and (sqlc.narg('search')::text is null or users.name ilike '%' || sqlc.narg('search') || '%' or users.email ilike '%' || sqlc.narg('search') || '%');

-- name: FilterUsersInWorkspace :many
select users.id from users
	inner join users_workspaces_relation
	on users.id = users_workspaces_relation.user_id
	where users_workspaces_relation.workspace_id = $1 and users.deleted = false and users_workspaces_relation.deleted = false
	and users.id = any(sqlc.arg(user_ids)::uuid[]);

-- name: GetUserIdsByRoleIds :many
select distinct role_users.user_id from roles_users_relation role_users
	inner join users_workspaces_relation
	on role_users.user_id = users_workspaces_relation.user_id and role_users.workspace_id = users_workspaces_relation.workspace_id
	where role_users.workspace_id = $1
	and role_users.role_id = any(sqlc.arg(role_ids)::uuid[])
	and users_workspaces_relation.deleted = false;

-- name: UpdateUserProfile :one
update users set name = $2, phone = $3, avatar = $4, locale = $5
where deleted = false and id = $1 returning *;

-- name: UpdateUserEmail :execrows
update users set email = $2, email_verified = false, token_version = token_version + 1
where deleted = false and id = $1 and password = $3;

-- name: SoftDeleteUser :execrows
update users set deleted = true where deleted = false and id = $1;

-- name: SetUserTwoFactorSecret :exec
update users set two_factor_secret = $2 where deleted = false and id = $1;

-- name: EnableUserTwoFactor :exec
update users set two_factor_enabled = true where deleted = false and id = $1;

-- name: DisableUserTwoFactor :exec
update users set two_factor_enabled = false, two_factor_secret = null where deleted = false and id = $1;

-- name: CreateRecoveryCode :exec
insert into user_recovery_codes (user_id, code_hash) values ($1, $2);

-- name: DeleteRecoveryCodes :exec
delete from user_recovery_codes where user_id = $1;

-- name: ConsumeRecoveryCode :execrows
update user_recovery_codes set used = true where user_id = $1 and code_hash = $2 and used = false;

-- name: CountUnusedRecoveryCodes :one
select count(*) from user_recovery_codes where user_id = $1 and used = false;

-- name: ListUsersWithTwoFactorSecret :many
select id, two_factor_secret from users where deleted = false and two_factor_secret is not null;

-- name: UpdateUserTwoFactorSecretIfUnchanged :execrows
update users set two_factor_secret = sqlc.arg(new_secret)
where deleted = false and id = $1 and two_factor_secret = sqlc.arg(old_secret);

-- name: DeleteSettledEmailOtps :exec
delete from user_email_otps where user_id = $1 and (used = true or expires_at < now());

-- name: CreateEmailOtp :exec
insert into user_email_otps (id, user_id, code_hash, expires_at) values ($1, $2, $3, $4);

-- name: ConsumeEmailOtp :execrows
update user_email_otps set used = true
where user_id = $1 and code_hash = $2 and used = false and expires_at > now();
