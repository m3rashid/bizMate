-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS agent_tool_calls (
  id uuid PRIMARY KEY,
  connection_id uuid NOT NULL,
  tool_name text NOT NULL,
  outcome text NOT NULL,
  duration_ms int NOT NULL DEFAULT 0,
  throttled boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS agent_tool_calls_connection_idx ON agent_tool_calls (connection_id, created_at DESC);
ALTER TABLE ONLY agent_tool_calls ADD CONSTRAINT fk_agent_tool_calls_connection FOREIGN KEY (connection_id) REFERENCES agent_connections(id) ON DELETE CASCADE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS agent_tool_calls CASCADE;
-- +goose StatementEnd
