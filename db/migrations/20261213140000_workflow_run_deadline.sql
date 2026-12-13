-- +goose Up
-- +goose StatementBegin
-- a run may wait on delays, but not forever
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS deadline_at timestamp with time zone NOT NULL DEFAULT (CURRENT_TIMESTAMP + interval '30 days');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS deadline_at;
-- +goose StatementEnd
