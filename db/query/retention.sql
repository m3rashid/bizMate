-- Every rule is batched: one unbounded DELETE on a big table would trip the pool's statement timeout and roll back the whole cleanup; callers loop until a batch returns fewer rows than the limit

-- name: ClearOldAgentRunPrompts :execrows
update agent_runs set prompt = ''
where id in (
  select old.id from agent_runs old
  where old.prompt <> '' and old.updated_at < $1
    and old.status in ('success', 'failed', 'canceled')
  limit $2
);

-- name: DeleteOldAgentRunEvents :execrows
delete from agent_run_events where id in (
  select old.id from agent_run_events old where old.created_at < $1 limit $2
);

-- name: ClearOldAgentActionPayloads :execrows
update agent_actions
set input = '{}'::jsonb, diff = '{}'::jsonb, undo_payload = null
where id in (
  select old.id from agent_actions old
  where old.created_at < $1
    -- only closed actions: an approved one may still be executed by the worker
    and old.status in ('done', 'failed', 'undone', 'rejected')
    and (old.input <> '{}'::jsonb or old.diff <> '{}'::jsonb or old.undo_payload is not null)
  limit $2
);

-- name: DeleteOldApprovals :execrows
delete from approval_requests where id in (
  select old.id from approval_requests old where old.created_at < $1 and old.status <> 'pending' limit $2
);

-- name: DeleteOldOAuthTokens :execrows
delete from oauth_tokens where id in (
  select old.id from oauth_tokens old
  where old.expires_at < $1 or (old.revoked_at is not null and old.revoked_at < $1)
  limit $2
);

-- name: DeleteOldAuthorizationCodes :execrows
delete from oauth_authorization_codes where code_hash in (
  select old.code_hash from oauth_authorization_codes old where old.expires_at < $1 limit $2
);

-- name: DeleteOldConsentGrants :execrows
delete from consent_grants where id in (
  select old.id from consent_grants old where old.created_at < $1 limit $2
);

-- name: DeleteOldAgentRuns :execrows
delete from agent_runs where id in (
  select old.id from agent_runs old
  where old.created_at < $1 and old.status in ('success', 'failed', 'canceled')
  limit $2
);

-- name: DeleteOldAgentConnections :execrows
delete from agent_connections where id in (
  select old.id from agent_connections old where old.status = 'revoked' and old.revoked_at < $1 limit $2
);

-- name: DeleteOldCreditAccounts :execrows
delete from credit_accounts
where id in (
  select account.id from credit_accounts account
  where account.period_start < $1
    and not exists (select 1 from credit_ledger entry where entry.account_id = account.id)
  limit $2
);

-- name: DeleteOldActivityLogs :execrows
delete from activity_logs where id in (
  select old.id from activity_logs old where old.time < $1 limit $2
);

-- name: DeleteOldFormDrafts :execrows
delete from form_drafts where id in (
  select old.id from form_drafts old where old.updated_at < $1 limit $2
);

-- name: DeleteOldFormViews :execrows
delete from form_views where id in (
  select old.id from form_views old where old.last_viewed_at < $1 limit $2
);
