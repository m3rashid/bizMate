-- +goose Up
-- +goose StatementBegin

-- Agent principals: an agent is owned by exactly one user and is never a
-- workspace member or a login identity. kind=external links it to an MCP
-- connection created by the OAuth flow (see the oauth migration).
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

-- one live built-in agent per owner per workspace; external connections are
-- separate principals and are not capped here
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

-- one row per domain mutation the agent wants to make. object_id is chosen at
-- proposal time so execution is idempotent. approval_id is a plain uuid (no
-- FK) because approval_requests points back at this table.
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

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS approval_requests CASCADE;
DROP TABLE IF EXISTS agent_actions CASCADE;
DROP TABLE IF EXISTS agent_runs CASCADE;
DROP TABLE IF EXISTS user_allowances CASCADE;
DROP TABLE IF EXISTS workspace_agent_policies CASCADE;
DROP TABLE IF EXISTS agent_scopes CASCADE;
DROP TABLE IF EXISTS agents CASCADE;
-- +goose StatementEnd
