-- +goose Up
-- +goose StatementBegin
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
  applied_at timestamp with time zone
);

ALTER TABLE ONLY workflow_commands ADD CONSTRAINT fk_workflow_commands_run FOREIGN KEY (run_id) REFERENCES workflow_runs(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_commands ADD CONSTRAINT fk_workflow_commands_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_commands ADD CONSTRAINT chk_workflow_commands_status CHECK (status IN ('pending', 'success', 'failed', 'canceled'));

CREATE INDEX IF NOT EXISTS idx_workflow_commands_run ON workflow_commands (run_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS workflow_commands;
-- +goose StatementEnd
