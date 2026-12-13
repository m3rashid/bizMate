-- +goose Up
-- +goose StatementBegin
-- DAG workflows: nodes + edges on the definition, a snapshot on the run, and
-- one row per node execution (the run's per-node ledger).
ALTER TABLE workflows ADD COLUMN IF NOT EXISTS graph jsonb NOT NULL DEFAULT '{"nodes":[],"edges":[]}'::jsonb;
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS graph_snapshot jsonb NOT NULL DEFAULT '{"nodes":[],"edges":[]}'::jsonb;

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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS workflow_run_nodes;
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS graph_snapshot;
ALTER TABLE workflows DROP COLUMN IF EXISTS graph;
-- +goose StatementEnd
