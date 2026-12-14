-- +goose Up
-- +goose StatementBegin
-- one token bucket per user per workspace: every agent and connection of a
-- user shares it, so a single user cannot hammer the system from many agents
CREATE TABLE IF NOT EXISTS agent_rate_buckets (
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  tokens numeric NOT NULL,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (user_id, workspace_id)
);

ALTER TABLE ONLY agent_rate_buckets ADD CONSTRAINT fk_agent_rate_buckets_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE ONLY agent_rate_buckets ADD CONSTRAINT fk_agent_rate_buckets_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS agent_rate_buckets CASCADE;
-- +goose StatementEnd
