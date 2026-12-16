-- +goose Up
-- +goose NO TRANSACTION
-- Retention scans these tables by age. Without an index every batch is a full
-- scan, so the batched cleanup would still get slower as the tables grow.
-- CONCURRENTLY keeps a deploy from blocking writes; the partial indexes match
-- the exact predicates in db/query/retention.sql.
CREATE INDEX CONCURRENTLY IF NOT EXISTS agent_run_events_created_idx ON agent_run_events (created_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS agent_runs_created_terminal_idx ON agent_runs (created_at) WHERE status IN ('success', 'failed', 'canceled');
CREATE INDEX CONCURRENTLY IF NOT EXISTS agent_actions_created_idx ON agent_actions (created_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS approval_requests_created_idx ON approval_requests (created_at) WHERE status <> 'pending';
CREATE INDEX CONCURRENTLY IF NOT EXISTS oauth_tokens_expires_idx ON oauth_tokens (expires_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS oauth_tokens_revoked_idx ON oauth_tokens (revoked_at) WHERE revoked_at IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS oauth_authorization_codes_expires_idx ON oauth_authorization_codes (expires_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS consent_grants_created_idx ON consent_grants (created_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS agent_connections_revoked_idx ON agent_connections (revoked_at) WHERE status = 'revoked';
CREATE INDEX CONCURRENTLY IF NOT EXISTS agent_elicitation_answers_created_idx ON agent_elicitation_answers (created_at);

-- +goose Down
-- +goose NO TRANSACTION
DROP INDEX CONCURRENTLY IF EXISTS agent_run_events_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_runs_created_terminal_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_actions_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS approval_requests_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS oauth_tokens_expires_idx;
DROP INDEX CONCURRENTLY IF EXISTS oauth_tokens_revoked_idx;
DROP INDEX CONCURRENTLY IF EXISTS oauth_authorization_codes_expires_idx;
DROP INDEX CONCURRENTLY IF EXISTS consent_grants_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_connections_revoked_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_elicitation_answers_created_idx;
