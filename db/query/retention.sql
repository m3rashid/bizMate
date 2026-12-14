-- name: ClearOldAgentRunPrompts :execrows
update agent_runs set prompt = ''
where prompt <> '' and updated_at < $1
  and status in ('success', 'failed', 'canceled');

-- name: DeleteOldAgentRunEvents :execrows
delete from agent_run_events where created_at < $1;

-- name: ClearOldAgentActionPayloads :execrows
update agent_actions
set input = '{}'::jsonb, diff = '{}'::jsonb, undo_payload = null
where created_at < $1;

-- name: DeleteOldApprovals :execrows
delete from approval_requests
where created_at < $1 and status <> 'pending';

-- name: DeleteOldOAuthTokens :execrows
delete from oauth_tokens
where expires_at < $1 or (revoked_at is not null and revoked_at < $1);

-- name: DeleteOldAuthorizationCodes :execrows
delete from oauth_authorization_codes where expires_at < $1;

-- name: DeleteOldConsentGrants :execrows
delete from consent_grants where created_at < $1;

-- name: DeleteOldAgentRuns :execrows
delete from agent_runs
where created_at < $1 and status in ('success', 'failed', 'canceled');

-- name: DeleteOldAgentConnections :execrows
delete from agent_connections
where status = 'revoked' and revoked_at < $1;

-- name: DeleteOldCreditAccounts :execrows
delete from credit_accounts ca
where ca.period_start < $1
  and not exists (select 1 from credit_ledger cl where cl.account_id = ca.id);
