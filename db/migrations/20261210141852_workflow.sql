-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS workflows (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  name VARCHAR(150) NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  trigger_type VARCHAR(50) NOT NULL,
  trigger_config jsonb NOT NULL DEFAULT '{}'::jsonb,
  conditions jsonb NOT NULL DEFAULT '{"match":"all","groups":[]}'::jsonb,
  actions jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_by_id uuid NOT NULL,
  updated_by_id uuid,
  run_count integer NOT NULL DEFAULT 0,
  last_run_at timestamp with time zone,
  deleted boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  -- the list card shows the latest outcome without opening run history
  last_run_status VARCHAR(20),
  last_run_error TEXT,
  -- DAG definition; draft holds the unpublished version (empty object = no draft)
  graph jsonb NOT NULL DEFAULT '{"nodes":[],"edges":[]}'::jsonb,
  consecutive_failures integer NOT NULL DEFAULT 0,
  draft jsonb NOT NULL DEFAULT '{}'::jsonb
);

ALTER TABLE ONLY workflows ADD CONSTRAINT fk_workflows_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflows ADD CONSTRAINT fk_workflows_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflows ADD CONSTRAINT fk_workflows_updated_by_user FOREIGN KEY (updated_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_workflows_workspace ON workflows (workspace_id, deleted);
CREATE INDEX IF NOT EXISTS idx_workflows_trigger ON workflows (trigger_type, enabled) WHERE deleted = false;

-- One row per attempt. The action log keeps per-action input/output/error so a
-- failed run is diagnosable without replaying it, and next_action_index lets a
-- delayed or retried run resume where it stopped.
CREATE TABLE IF NOT EXISTS workflow_runs (
  id uuid PRIMARY KEY,
  workflow_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'queued',
  trigger_type VARCHAR(50) NOT NULL,
  trigger_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  idempotency_key TEXT,
  actions_snapshot jsonb NOT NULL DEFAULT '[]'::jsonb,
  action_log jsonb NOT NULL DEFAULT '[]'::jsonb,
  next_action_index integer NOT NULL DEFAULT 0,
  conditions_matched boolean,
  depth integer NOT NULL DEFAULT 0,
  retry_of uuid,
  error TEXT,
  started_at timestamp with time zone,
  resume_at timestamp with time zone,
  finished_at timestamp with time zone,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  -- claimed_at marks the run a worker has taken off the queue, so a redelivered
  -- message can be recognised as a duplicate and dropped.
  claimed_at timestamp with time zone,
  -- the object that fired the trigger (form response, task, calendar event,
  -- invite...), so a run links back to its source. Text because form responses
  -- are Mongo ObjectID hex while the rest are UUIDs.
  source_type varchar(30),
  source_id text,
  cancel_requested_at timestamp with time zone,
  graph_snapshot jsonb NOT NULL DEFAULT '{"nodes":[],"edges":[]}'::jsonb,
  -- a run may wait on delays, but not forever
  deadline_at timestamp with time zone NOT NULL DEFAULT (CURRENT_TIMESTAMP + interval '30 days'),
  -- guards against counting the same run twice when parallel graph nodes finish together
  outcome_recorded boolean NOT NULL DEFAULT false,
  -- durable per-action retry: the run parks at the failed action with a backoff
  -- and the scheduler resumes it, instead of failing on the first transient error
  retry_attempt integer NOT NULL DEFAULT 0
);

ALTER TABLE ONLY workflow_runs ADD CONSTRAINT fk_workflow_runs_workflow FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_runs ADD CONSTRAINT fk_workflow_runs_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_runs ADD CONSTRAINT chk_workflow_runs_status CHECK (status IN ('queued', 'running', 'waiting', 'success', 'failed', 'skipped', 'canceled'));

CREATE INDEX IF NOT EXISTS idx_workflow_runs_workflow ON workflow_runs (workflow_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_runs_workspace ON workflow_runs (workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_runs_waiting ON workflow_runs (resume_at) WHERE status = 'waiting';
CREATE UNIQUE INDEX IF NOT EXISTS uq_workflow_runs_idempotency ON workflow_runs (workflow_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_workflow_runs_claimable ON workflow_runs (status, created_at) WHERE status IN ('queued', 'waiting');
CREATE INDEX IF NOT EXISTS idx_workflow_runs_source ON workflow_runs (workspace_id, source_type, source_id);

-- A domain write requested by the worker and applied by the API. The primary
-- key is the idempotency guard: a redelivered message cannot apply twice, and
-- the row is completed in the same transaction as the domain write.
CREATE TABLE IF NOT EXISTS workflow_commands (
  command_id text PRIMARY KEY,
  run_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  action_index integer NOT NULL,
  type varchar(50) NOT NULL,
  status varchar(20) NOT NULL DEFAULT 'pending',
  output jsonb,
  error text,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  applied_at timestamp with time zone,
  -- graph nodes have no action index; the node id identifies the command instead
  node_id text
);

ALTER TABLE ONLY workflow_commands ADD CONSTRAINT fk_workflow_commands_run FOREIGN KEY (run_id) REFERENCES workflow_runs(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_commands ADD CONSTRAINT fk_workflow_commands_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_commands ADD CONSTRAINT chk_workflow_commands_status CHECK (status IN ('pending', 'success', 'failed', 'canceled'));

CREATE INDEX IF NOT EXISTS idx_workflow_commands_run ON workflow_commands (run_id);

-- DAG workflows: one row per node execution (the run's per-node ledger).
CREATE TABLE IF NOT EXISTS workflow_run_nodes (
  run_id uuid NOT NULL,
  node_id text NOT NULL,
  status varchar(20) NOT NULL DEFAULT 'pending',
  attempt integer NOT NULL DEFAULT 0,
  output jsonb,
  error text,
  started_at timestamp with time zone,
  finished_at timestamp with time zone,
  resume_at timestamp with time zone,
  PRIMARY KEY (run_id, node_id)
);

ALTER TABLE ONLY workflow_run_nodes ADD CONSTRAINT fk_workflow_run_nodes_run FOREIGN KEY (run_id) REFERENCES workflow_runs(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_run_nodes ADD CONSTRAINT chk_workflow_run_nodes_status CHECK (status IN ('pending', 'queued', 'running', 'waiting', 'success', 'failed', 'skipped', 'canceled'));

CREATE INDEX IF NOT EXISTS idx_workflow_run_nodes_due ON workflow_run_nodes (resume_at) WHERE status = 'waiting';
CREATE INDEX IF NOT EXISTS idx_workflow_run_nodes_run ON workflow_run_nodes (run_id, status);

-- every publish or rollback appends an immutable version row
CREATE TABLE IF NOT EXISTS workflow_versions (
  id uuid PRIMARY KEY,
  workflow_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  definition jsonb NOT NULL,
  created_by_id uuid NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY workflow_versions ADD CONSTRAINT fk_workflow_versions_workflow FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_versions ADD CONSTRAINT fk_workflow_versions_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_versions ADD CONSTRAINT fk_workflow_versions_created_by FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_workflow_versions_workflow ON workflow_versions (workflow_id, created_at DESC);

-- Workspaces created before the workflow object type existed never received
-- it on their default roles. Patch the seeded roles by name, keeping every
-- permission they already hold; custom roles are left for their owners.
update roles set permissions = permissions || jsonb_build_array(
	jsonb_build_object(
		'object_type', 'workflow',
		'object_id', '00000000-0000-0000-0000-000000000000',
		'user_id', '00000000-0000-0000-0000-000000000000',
		'level', case lower(name) when 'admin' then 62 else 2 end
	)
)
where lower(name) in ('admin', 'member', 'viewer')
	and not exists (
		select 1 from jsonb_array_elements(permissions) as permission
		where permission->>'object_type' = 'workflow'
	);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS workflow_versions;
DROP TABLE IF EXISTS workflow_run_nodes;
DROP TABLE IF EXISTS workflow_commands;
DROP TABLE IF EXISTS workflow_runs;
DROP TABLE IF EXISTS workflows;
-- Data backfill only: workflow access can be revoked from the roles UI.
-- +goose StatementEnd
