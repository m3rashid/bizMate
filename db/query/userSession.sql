-- name: CreateUserSession :exec
insert into user_sessions (id, user_id, user_agent, ip) values ($1, $2, $3, $4);

-- name: GetUserSession :one
select * from user_sessions where id = $1 and revoked = false;

-- name: GetUserSessionWithTokenVersion :one
-- the auth middleware needs the session, its owner and the user's token
-- version: one round trip instead of three
select s.id, s.user_id, s.user_agent, s.ip, s.created_at, s.last_seen_at, s.revoked, u.token_version
from user_sessions s
join users u on u.id = s.user_id
where s.id = $1 and s.revoked = false and u.deleted = false;

-- name: GetUserSessionWithTokenVersionForWorkspace :one
-- same row, but only while the user is a member of the URL workspace: this
-- replaces the separate membership lookup
select s.id, s.user_id, s.user_agent, s.ip, s.created_at, s.last_seen_at, s.revoked, u.token_version
from user_sessions s
join users u on u.id = s.user_id
where s.id = $1 and s.revoked = false and u.deleted = false
  and exists (
    select 1 from users_workspaces_relation m
    where m.user_id = s.user_id and m.workspace_id = $2 and m.deleted = false
  );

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
