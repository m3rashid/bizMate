-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS agent_elicitation_answers (
  id text PRIMARY KEY,
  answer jsonb NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS agent_elicitation_answers CASCADE;
-- +goose StatementEnd
