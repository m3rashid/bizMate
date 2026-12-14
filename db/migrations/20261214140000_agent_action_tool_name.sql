-- +goose Up
-- +goose StatementBegin
-- the executor needs to know which tool produced an action when it resumes
-- after approval; the diff alone does not identify it
ALTER TABLE agent_actions ADD COLUMN IF NOT EXISTS tool_name text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE agent_actions DROP COLUMN IF EXISTS tool_name;
-- +goose StatementEnd
