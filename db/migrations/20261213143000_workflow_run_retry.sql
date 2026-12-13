-- +goose Up
-- +goose StatementBegin
-- durable per-action retry: the run parks at the failed action with a backoff
-- and the scheduler resumes it, instead of failing on the first transient error
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS retry_attempt integer NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS retry_attempt;
-- +goose StatementEnd
