-- name: CreateUserSession :exec
insert into user_sessions (id, user_id, user_agent, ip) values ($1, $2, $3, $4);

-- name: GetUserSession :one
select * from user_sessions where id = $1 and revoked = false;

-- name: TouchUserSession :exec
update user_sessions set last_seen_at = CURRENT_TIMESTAMP where id = $1;

-- name: ListUserSessions :many
select * from user_sessions
where user_id = $1 and revoked = false
	and last_seen_at > CURRENT_TIMESTAMP - interval '24 hours'
order by last_seen_at desc;

-- name: RevokeUserSession :execrows
update user_sessions set revoked = true where id = $1 and user_id = $2;

-- name: RevokeOtherUserSessions :exec
update user_sessions set revoked = true where user_id = $1 and id <> $2;

-- name: RevokeAllUserSessions :exec
update user_sessions set revoked = true where user_id = $1;
