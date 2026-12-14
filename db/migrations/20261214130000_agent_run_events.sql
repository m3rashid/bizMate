-- +goose Up
-- +goose StatementBegin

-- append-only stream of run events, used for SSE replay by seq. Events for one
-- run are written by its single executor, so the max(seq)+1 append is safe.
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

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS agent_run_events CASCADE;
-- +goose StatementEnd
