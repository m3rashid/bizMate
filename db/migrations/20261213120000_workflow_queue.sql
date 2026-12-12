-- +goose Up
-- +goose StatementBegin
-- claimed_at marks the run a worker has taken off the queue, so a redelivered
-- message can be recognised as a duplicate and dropped.
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS claimed_at timestamp with time zone;

CREATE INDEX IF NOT EXISTS idx_workflow_runs_claimable ON workflow_runs (status, created_at) WHERE status IN ('queued', 'waiting');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_workflow_runs_claimable;
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS claimed_at;
-- +goose StatementEnd
