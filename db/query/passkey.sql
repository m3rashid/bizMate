-- name: CreateUserPasskey :exec
insert into user_passkeys (id, user_id, credential_id, credential, name) values ($1, $2, $3, $4, $5);

-- name: ListUserPasskeys :many
select id, user_id, credential, name, created_at, last_used_at from user_passkeys where user_id = $1 order by created_at;

-- name: UpdateUserPasskeyCredential :exec
update user_passkeys set credential = $2, last_used_at = now() where credential_id = $1;

-- name: DeleteUserPasskey :execrows
delete from user_passkeys where id = $1 and user_id = $2;
