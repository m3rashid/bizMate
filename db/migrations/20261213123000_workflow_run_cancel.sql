-- +goose Up
-- +goose StatementBegin
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS cancel_requested_at timestamp with time zone;

ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS chk_workflow_runs_status;
ALTER TABLE workflow_runs ADD CONSTRAINT chk_workflow_runs_status CHECK (status IN ('queued', 'running', 'waiting', 'success', 'failed', 'skipped', 'canceled'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS chk_workflow_runs_status;
ALTER TABLE workflow_runs ADD CONSTRAINT chk_workflow_runs_status CHECK (status IN ('queued', 'running', 'waiting', 'success', 'failed', 'skipped'));
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS cancel_requested_at;
-- +goose StatementEnd
