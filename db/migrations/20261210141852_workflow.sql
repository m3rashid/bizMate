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
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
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
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY workflow_runs ADD CONSTRAINT fk_workflow_runs_workflow FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_runs ADD CONSTRAINT fk_workflow_runs_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_runs ADD CONSTRAINT chk_workflow_runs_status CHECK (status IN ('queued', 'running', 'waiting', 'success', 'failed', 'skipped'));

CREATE INDEX IF NOT EXISTS idx_workflow_runs_workflow ON workflow_runs (workflow_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_runs_workspace ON workflow_runs (workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_runs_waiting ON workflow_runs (resume_at) WHERE status = 'waiting';
CREATE UNIQUE INDEX IF NOT EXISTS uq_workflow_runs_idempotency ON workflow_runs (workflow_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS workflow_runs;
DROP TABLE IF EXISTS workflows;
-- +goose StatementEnd
