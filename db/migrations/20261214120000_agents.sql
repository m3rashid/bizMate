-- +goose Up
-- +goose StatementBegin

-- Agent principals: an agent is owned by exactly one user and is never a workspace member or a login identity; kind=external links it to an MCP connection created by the OAuth flow (see the oauth migration)
CREATE TABLE IF NOT EXISTS agents (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  owner_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind in ('builtin', 'external')),
  name text NOT NULL,
  avatar text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'active' CHECK (status in ('active', 'paused', 'archived')),
  approval_policy text NOT NULL DEFAULT 'read_only'
    CHECK (approval_policy in ('read_only', 'ask', 'act_within_scope')),
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- one live built-in agent per owner per workspace; external connections are separate principals and are not capped here
CREATE UNIQUE INDEX IF NOT EXISTS agents_one_builtin_per_owner
  ON agents (workspace_id, owner_id)
  WHERE kind = 'builtin' AND status <> 'archived';
CREATE INDEX IF NOT EXISTS agents_workspace_owner_idx ON agents (workspace_id, owner_id);

ALTER TABLE ONLY agents ADD CONSTRAINT fk_agents_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY agents ADD CONSTRAINT fk_agents_owner FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE CASCADE;

-- granted scope, in the same object-type/level vocabulary as roles
CREATE TABLE IF NOT EXISTS agent_scopes (
  agent_id uuid NOT NULL,
  object_type text NOT NULL,
  level int NOT NULL CHECK (level > 0 AND level <= 127),
  PRIMARY KEY (agent_id, object_type)
);

ALTER TABLE ONLY agent_scopes ADD CONSTRAINT fk_agent_scopes_agent FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE;

-- one row per workspace: the admin-controlled envelope for every agent
CREATE TABLE IF NOT EXISTS workspace_agent_policies (
  workspace_id uuid PRIMARY KEY,
  enabled boolean NOT NULL DEFAULT false,
  external_policy text NOT NULL DEFAULT 'allowlist'
    CHECK (external_policy in ('closed', 'allowlist', 'open')),
  forbidden_object_types jsonb NOT NULL DEFAULT '[]'::jsonb,
  approval_floor jsonb NOT NULL DEFAULT '[]'::jsonb,
  pool_limit numeric NOT NULL DEFAULT 0 CHECK (pool_limit >= 0),
  period_start date NOT NULL,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY workspace_agent_policies ADD CONSTRAINT fk_workspace_agent_policies_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;

-- per-user sub-limit inside the workspace credit pool, per billing period
CREATE TABLE IF NOT EXISTS user_allowances (
  workspace_id uuid NOT NULL,
  user_id uuid NOT NULL,
  period_start date NOT NULL,
  "limit" numeric NOT NULL DEFAULT 0 CHECK ("limit" >= 0),
  PRIMARY KEY (workspace_id, user_id, period_start)
);

ALTER TABLE ONLY user_allowances ADD CONSTRAINT fk_user_allowances_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY user_allowances ADD CONSTRAINT fk_user_allowances_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS agent_runs (
  id uuid PRIMARY KEY,
  agent_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  owner_id uuid NOT NULL,
  trigger text NOT NULL,
  prompt text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'queued'
    CHECK (status in ('queued', 'running', 'waiting_approval', 'success', 'failed', 'canceled')),
  credits_reserved numeric NOT NULL DEFAULT 0 CHECK (credits_reserved >= 0),
  credits_settled numeric NOT NULL DEFAULT 0 CHECK (credits_settled >= 0),
  error_code text,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS agent_runs_agent_idx ON agent_runs (agent_id, created_at DESC);
CREATE INDEX IF NOT EXISTS agent_runs_workspace_idx ON agent_runs (workspace_id, created_at DESC);

ALTER TABLE ONLY agent_runs ADD CONSTRAINT fk_agent_runs_agent FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_runs ADD CONSTRAINT fk_agent_runs_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_runs ADD CONSTRAINT fk_agent_runs_owner FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE CASCADE;

-- one row per domain mutation the agent wants to make: object_id is chosen at proposal time so execution is idempotent, and approval_id is a plain uuid (no FK) because approval_requests points back at this table
CREATE TABLE IF NOT EXISTS agent_actions (
  id uuid PRIMARY KEY,
  run_id uuid NOT NULL,
  object_type text NOT NULL,
  object_id uuid NOT NULL,
  operation text NOT NULL,
  input jsonb NOT NULL DEFAULT '{}'::jsonb,
  diff jsonb NOT NULL DEFAULT '{}'::jsonb,
  risk text NOT NULL CHECK (risk in ('low', 'high')),
  status text NOT NULL DEFAULT 'proposed'
    CHECK (status in ('proposed', 'pending_approval', 'approved', 'executing', 'done', 'failed', 'undone', 'rejected')),
  approval_id uuid,
  undo_payload jsonb,
  undo_expires_at timestamp with time zone,
  executed_at timestamp with time zone,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS agent_actions_run_idx ON agent_actions (run_id);
CREATE INDEX IF NOT EXISTS agent_actions_status_idx ON agent_actions (status);

ALTER TABLE ONLY agent_actions ADD CONSTRAINT fk_agent_actions_run FOREIGN KEY (run_id) REFERENCES agent_runs(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS approval_requests (
  id uuid PRIMARY KEY,
  action_id uuid NOT NULL UNIQUE,
  owner_id uuid NOT NULL,
  approver_id uuid,
  status text NOT NULL DEFAULT 'pending'
    CHECK (status in ('pending', 'approved', 'rejected', 'expired', 'canceled')),
  decision_note text,
  decided_at timestamp with time zone,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS approval_requests_pending_idx ON approval_requests (status, owner_id);

ALTER TABLE ONLY approval_requests ADD CONSTRAINT fk_approval_requests_action FOREIGN KEY (action_id) REFERENCES agent_actions(id) ON DELETE CASCADE;
ALTER TABLE ONLY approval_requests ADD CONSTRAINT fk_approval_requests_owner FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY approval_requests ADD CONSTRAINT fk_approval_requests_approver FOREIGN KEY (approver_id) REFERENCES users(id) ON DELETE SET NULL;

-- append-only stream of run events, used for SSE replay by seq; events for one run are written by its single executor, so the max(seq)+1 append is safe
CREATE TABLE IF NOT EXISTS agent_run_events (
  id bigserial PRIMARY KEY,
  run_id uuid NOT NULL,
  seq int NOT NULL,
  type text NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (run_id, seq)
);
CREATE INDEX IF NOT EXISTS agent_run_events_run_idx ON agent_run_events (run_id, seq);

ALTER TABLE ONLY agent_run_events ADD CONSTRAINT fk_agent_run_events_run FOREIGN KEY (run_id) REFERENCES agent_runs(id) ON DELETE CASCADE;

-- the executor needs to know which tool produced an action when it resumes after approval; the diff alone does not identify it
ALTER TABLE agent_actions ADD COLUMN IF NOT EXISTS tool_name text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS credit_accounts (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  user_id uuid,
  kind text NOT NULL CHECK (kind in ('pool', 'allowance', 'background')),
  period_start date NOT NULL,
  "limit" numeric NOT NULL DEFAULT 0 CHECK ("limit" >= 0),
  reserved numeric NOT NULL DEFAULT 0,
  used numeric NOT NULL DEFAULT 0,
  CHECK (reserved >= 0 AND used >= 0 AND reserved + used <= "limit")
);

-- one pool and one background account per workspace and period, one allowance per user and period
CREATE UNIQUE INDEX IF NOT EXISTS credit_accounts_workspace_uniq
  ON credit_accounts (workspace_id, kind, period_start) WHERE user_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS credit_accounts_user_uniq
  ON credit_accounts (workspace_id, user_id, kind, period_start) WHERE user_id IS NOT NULL;

ALTER TABLE ONLY credit_accounts ADD CONSTRAINT fk_credit_accounts_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY credit_accounts ADD CONSTRAINT fk_credit_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- append-only journal of reserved and used deltas; the account balances are a materialization of this journal and can always be reconciled from it
CREATE TABLE IF NOT EXISTS credit_ledger (
  id uuid PRIMARY KEY,
  step_id uuid NOT NULL,
  account_id uuid NOT NULL,
  run_id uuid,
  action_id uuid,
  kind text NOT NULL CHECK (kind in ('reserve', 'settle', 'refund')),
  reserved_delta numeric NOT NULL DEFAULT 0,
  used_delta numeric NOT NULL DEFAULT 0,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS credit_ledger_step_kind_uniq ON credit_ledger (step_id, account_id, kind);
-- a reservation is closed exactly once: settle or refund, never both
CREATE UNIQUE INDEX IF NOT EXISTS credit_ledger_final_uniq ON credit_ledger (step_id, account_id) WHERE kind in ('settle', 'refund');
CREATE INDEX IF NOT EXISTS credit_ledger_account_idx ON credit_ledger (account_id);

ALTER TABLE ONLY credit_ledger ADD CONSTRAINT fk_credit_ledger_account FOREIGN KEY (account_id) REFERENCES credit_accounts(id) ON DELETE CASCADE;
ALTER TABLE ONLY credit_ledger ADD CONSTRAINT fk_credit_ledger_run FOREIGN KEY (run_id) REFERENCES agent_runs(id) ON DELETE SET NULL;
ALTER TABLE ONLY credit_ledger ADD CONSTRAINT fk_credit_ledger_action FOREIGN KEY (action_id) REFERENCES agent_actions(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS agent_schedules (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  agent_id uuid NOT NULL,
  prompt text NOT NULL,
  schedule text NOT NULL,
  timezone text NOT NULL DEFAULT 'UTC',
  enabled boolean NOT NULL DEFAULT true,
  last_run_at timestamp with time zone,
  next_run_at timestamp with time zone NOT NULL,
  created_by_id uuid NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS agent_schedules_due_idx ON agent_schedules (next_run_at) WHERE enabled;
CREATE INDEX IF NOT EXISTS agent_schedules_agent_idx ON agent_schedules (agent_id);

ALTER TABLE ONLY agent_schedules ADD CONSTRAINT fk_agent_schedules_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_schedules ADD CONSTRAINT fk_agent_schedules_agent FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_schedules ADD CONSTRAINT fk_agent_schedules_created_by FOREIGN KEY (created_by_id) REFERENCES users(id) ON DELETE CASCADE;

ALTER TABLE workspace_agent_policies
  ADD COLUMN IF NOT EXISTS background_enabled boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS background_limit numeric NOT NULL DEFAULT 0 CHECK (background_limit >= 0);

-- one token bucket per user per workspace: every agent and connection of a user shares it, so a single user cannot hammer the system from many agents
CREATE TABLE IF NOT EXISTS agent_rate_buckets (
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  tokens numeric NOT NULL,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (user_id, workspace_id)
);

ALTER TABLE ONLY agent_rate_buckets ADD CONSTRAINT fk_agent_rate_buckets_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_rate_buckets ADD CONSTRAINT fk_agent_rate_buckets_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS agent_elicitation_answers (
  id text PRIMARY KEY,
  answer jsonb NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- answers are short-lived and were keyed by id alone, so any connection that learned an id could overwrite or pre-empt another's answer; unbound rows cannot be trusted, so drop them
DELETE FROM agent_elicitation_answers;
ALTER TABLE agent_elicitation_answers ADD COLUMN connection_id uuid;
ALTER TABLE agent_elicitation_answers ALTER COLUMN connection_id SET NOT NULL;
ALTER TABLE agent_elicitation_answers DROP CONSTRAINT agent_elicitation_answers_pkey;
ALTER TABLE agent_elicitation_answers ADD PRIMARY KEY (id, connection_id);

-- Credits are whole units: bigint instead of numeric keeps every balance and delta an integer in Go too, so money arithmetic never runs through float64. Fractional data is refused rather than silently rounded: the rounding policy is a product decision, not a migration side effect
DO $$
DECLARE
  fractional integer;
BEGIN
  SELECT count(*) INTO fractional FROM (
    SELECT 1 FROM workspace_agent_policies WHERE pool_limit <> trunc(pool_limit) OR background_limit <> trunc(background_limit)
    UNION ALL
    SELECT 1 FROM user_allowances WHERE "limit" <> trunc("limit")
    UNION ALL
    SELECT 1 FROM credit_accounts WHERE "limit" <> trunc("limit") OR reserved <> trunc(reserved) OR used <> trunc(used)
    UNION ALL
    SELECT 1 FROM credit_ledger WHERE reserved_delta <> trunc(reserved_delta) OR used_delta <> trunc(used_delta)
    UNION ALL
    SELECT 1 FROM agent_runs WHERE credits_reserved <> trunc(credits_reserved) OR credits_settled <> trunc(credits_settled)
  ) rows_with_fractions;
  IF fractional > 0 THEN
    RAISE EXCEPTION 'fractional credit values exist (% rows); decide the rounding policy before migrating', fractional;
  END IF;
END $$;

ALTER TABLE workspace_agent_policies ALTER COLUMN pool_limit TYPE bigint, ALTER COLUMN background_limit TYPE bigint;
ALTER TABLE user_allowances ALTER COLUMN "limit" TYPE bigint;
ALTER TABLE credit_accounts ALTER COLUMN "limit" TYPE bigint, ALTER COLUMN reserved TYPE bigint, ALTER COLUMN used TYPE bigint;
ALTER TABLE credit_ledger ALTER COLUMN reserved_delta TYPE bigint, ALTER COLUMN used_delta TYPE bigint;
ALTER TABLE agent_runs ALTER COLUMN credits_reserved TYPE bigint, ALTER COLUMN credits_settled TYPE bigint;

-- Retention scans these tables by age; without an index every batch is a full scan and cleanup slows as the tables grow. The partial indexes match the exact predicates in db/query/retention.sql
CREATE INDEX IF NOT EXISTS agent_run_events_created_idx ON agent_run_events (created_at);
CREATE INDEX IF NOT EXISTS agent_runs_created_terminal_idx ON agent_runs (created_at) WHERE status IN ('success', 'failed', 'canceled');
CREATE INDEX IF NOT EXISTS agent_actions_created_idx ON agent_actions (created_at);
CREATE INDEX IF NOT EXISTS approval_requests_created_idx ON approval_requests (created_at) WHERE status <> 'pending';
CREATE INDEX IF NOT EXISTS agent_elicitation_answers_created_idx ON agent_elicitation_answers (created_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS agent_elicitation_answers_created_idx;
DROP INDEX IF EXISTS approval_requests_created_idx;
DROP INDEX IF EXISTS agent_actions_created_idx;
DROP INDEX IF EXISTS agent_runs_created_terminal_idx;
DROP INDEX IF EXISTS agent_run_events_created_idx;

ALTER TABLE workspace_agent_policies ALTER COLUMN pool_limit TYPE numeric, ALTER COLUMN background_limit TYPE numeric;
ALTER TABLE user_allowances ALTER COLUMN "limit" TYPE numeric;
ALTER TABLE credit_accounts ALTER COLUMN "limit" TYPE numeric, ALTER COLUMN reserved TYPE numeric, ALTER COLUMN used TYPE numeric;
ALTER TABLE credit_ledger ALTER COLUMN reserved_delta TYPE numeric, ALTER COLUMN used_delta TYPE numeric;
ALTER TABLE agent_runs ALTER COLUMN credits_reserved TYPE numeric, ALTER COLUMN credits_settled TYPE numeric;

DELETE FROM agent_elicitation_answers;
ALTER TABLE agent_elicitation_answers DROP CONSTRAINT agent_elicitation_answers_pkey;
ALTER TABLE agent_elicitation_answers ADD PRIMARY KEY (id);
ALTER TABLE agent_elicitation_answers DROP COLUMN connection_id;

DROP TABLE IF EXISTS agent_elicitation_answers CASCADE;

DROP TABLE IF EXISTS agent_rate_buckets CASCADE;

ALTER TABLE workspace_agent_policies
  DROP COLUMN IF EXISTS background_enabled,
  DROP COLUMN IF EXISTS background_limit;

DROP TABLE IF EXISTS agent_schedules CASCADE;

DROP TABLE IF EXISTS credit_ledger CASCADE;
DROP TABLE IF EXISTS credit_accounts CASCADE;

ALTER TABLE agent_actions DROP COLUMN IF EXISTS tool_name;

DROP TABLE IF EXISTS agent_run_events CASCADE;

DROP TABLE IF EXISTS approval_requests CASCADE;
DROP TABLE IF EXISTS agent_actions CASCADE;
DROP TABLE IF EXISTS agent_runs CASCADE;
DROP TABLE IF EXISTS user_allowances CASCADE;
DROP TABLE IF EXISTS workspace_agent_policies CASCADE;
DROP TABLE IF EXISTS agent_scopes CASCADE;
DROP TABLE IF EXISTS agents CASCADE;
-- +goose StatementEnd
