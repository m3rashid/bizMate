-- name: CreateOAuthClient :one
insert into oauth_clients (id, name, redirect_uris, status, workspace_id, created_by)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: GetOAuthClient :one
select * from oauth_clients where id = $1;

-- name: UpdateOAuthClientStatus :one
update oauth_clients set status = $2 where id = $1 returning *;

-- name: UpsertAllowedClient :one
insert into allowed_clients (workspace_id, client_id, max_scopes, require_approval)
values ($1, $2, $3, $4)
on conflict (workspace_id, client_id) do update
  set max_scopes = excluded.max_scopes, require_approval = excluded.require_approval
returning *;

-- name: GetAllowedClient :one
select * from allowed_clients where workspace_id = $1 and client_id = $2;

-- name: ListAllowedClients :many
select ac.*, oc.name as client_name, oc.status as client_status
from allowed_clients ac
join oauth_clients oc on oc.id = ac.client_id
where ac.workspace_id = $1
order by oc.name;

-- name: ListPendingOAuthClients :many
select * from oauth_clients
where status = 'pending' and (workspace_id is null or workspace_id = sqlc.arg(workspace_id)::uuid)
order by created_at;

-- name: ClaimOAuthClientWorkspace :one
update oauth_clients set workspace_id = coalesce(workspace_id, $2)
where id = $1
returning *;

-- name: DeleteAllowedClient :exec
delete from allowed_clients where workspace_id = $1 and client_id = $2;

-- name: CreateAgentConnection :one
insert into agent_connections (id, agent_id, client_id, user_id, workspace_id, scopes)
values ($1, $2, $3, $4, $5, $6)
returning *;

-- name: GetAgentConnection :one
select * from agent_connections where id = $1;

-- name: GetActiveConnection :one
select * from agent_connections
where client_id = $1 and user_id = $2 and workspace_id = $3 and status = 'active';

-- name: ListAgentConnectionsForUser :many
select * from agent_connections
where user_id = $1 and workspace_id = $2
order by created_at desc;

-- name: ListAgentConnectionsForWorkspace :many
select * from agent_connections
where workspace_id = $1
order by created_at desc;

-- name: ListAgentConnectionsForUserWithClient :many
select ac.*, oc.name as client_name
from agent_connections ac
join oauth_clients oc on oc.id = ac.client_id
where ac.user_id = $1 and ac.workspace_id = $2
order by ac.created_at desc;

-- name: ListAgentConnectionsForWorkspaceWithClient :many
select ac.*, oc.name as client_name
from agent_connections ac
join oauth_clients oc on oc.id = ac.client_id
where ac.workspace_id = $1
order by ac.created_at desc;

-- name: UpdateConnectionScopes :one
update agent_connections set scopes = $2 where id = $1 returning *;

-- name: RevokeAgentConnection :one
update agent_connections set status = 'revoked', revoked_at = now()
where id = $1 and status <> 'revoked'
returning *;

-- name: SetAgentConnectionStatus :one
update agent_connections set status = $2 where id = $1 returning *;

-- name: TouchAgentConnection :exec
update agent_connections
set last_used_at = now(), tool_call_count = tool_call_count + 1
where id = $1;

-- name: InsertAgentToolCall :exec
insert into agent_tool_calls (id, connection_id, tool_name, outcome, duration_ms, throttled)
values ($1, $2, $3, $4, $5, $6);

-- name: CreateAuthorizationCode :one
insert into oauth_authorization_codes
  (code_hash, client_id, user_id, workspace_id, scopes, redirect_uri, code_challenge, resource, expires_at)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
returning *;

-- name: GetAuthorizationCodeForUpdate :one
select * from oauth_authorization_codes where code_hash = $1 for update;

-- name: MarkAuthorizationCodeUsed :exec
update oauth_authorization_codes set used = true where code_hash = $1;

-- name: CreateOAuthToken :one
insert into oauth_tokens
  (id, client_id, connection_id, user_id, workspace_id, kind, token_hash, family_id, scopes, expires_at, resource)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
returning *;

-- name: GetOAuthTokenByHash :one
select * from oauth_tokens where token_hash = $1;

-- name: GetOAuthTokenByHashForUpdate :one
select * from oauth_tokens where token_hash = $1 for update;

-- name: RevokeOAuthToken :exec
update oauth_tokens set revoked_at = now() where id = $1 and revoked_at is null;

-- name: RevokeTokenFamily :exec
update oauth_tokens set revoked_at = now() where family_id = $1 and revoked_at is null;

-- name: CountActiveTokensInFamily :one
select count(*) from oauth_tokens where family_id = $1 and revoked_at is null;

-- name: RevokeConnectionTokens :exec
update oauth_tokens set revoked_at = now() where connection_id = $1 and revoked_at is null;

-- name: TouchOAuthToken :exec
update oauth_tokens set last_used_at = now() where id = $1;

-- name: RevokeUserConnectionTokens :exec
update oauth_tokens set revoked_at = now()
where revoked_at is null
  and connection_id in (select id from agent_connections where agent_connections.user_id = $1);

-- name: RevokeUserConnections :many
update agent_connections set status = 'revoked', revoked_at = now()
where user_id = $1 and status = 'active'
returning id, workspace_id, agent_id, user_id;

-- name: RevokeWorkspaceConnectionTokens :exec
update oauth_tokens set revoked_at = now()
where revoked_at is null
  and connection_id in (select agent_connections.id from agent_connections where agent_connections.workspace_id = $1);

-- name: RevokeWorkspaceConnections :many
update agent_connections set status = 'revoked', revoked_at = now()
where workspace_id = $1 and status <> 'revoked'
returning id, workspace_id, agent_id, user_id;

-- name: CountRecentConnectionsForUser :one
select count(*) from agent_connections
where user_id = $1 and workspace_id = $2 and created_at > $3;

-- name: SaveElicitationAnswer :exec
insert into agent_elicitation_answers (id, connection_id, answer) values ($1, $2, $3)
on conflict (id, connection_id) do update set answer = excluded.answer;

-- name: GetElicitationAnswer :one
select answer from agent_elicitation_answers where id = $1 and connection_id = $2;

-- name: DeleteElicitationAnswer :exec
delete from agent_elicitation_answers where id = $1 and connection_id = $2;

-- name: DeleteOldElicitationAnswers :execrows
delete from agent_elicitation_answers where ctid in (
  select old.ctid from agent_elicitation_answers old where old.created_at < $1 limit $2
);

-- name: CreateConsentGrant :one
insert into consent_grants (id, user_id, client_id, workspace_id, scopes, decision)
values ($1, $2, $3, $4, $5, $6)
returning *;
