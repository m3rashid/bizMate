-- +goose Up
-- +goose StatementBegin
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS agent_schedules CASCADE;
-- +goose StatementEnd
