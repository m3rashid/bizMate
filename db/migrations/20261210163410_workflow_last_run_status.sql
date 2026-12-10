-- +goose Up
-- +goose StatementBegin
-- The list card shows the latest outcome without opening run history.
ALTER TABLE workflows ADD COLUMN last_run_status VARCHAR(20);
ALTER TABLE workflows ADD COLUMN last_run_error TEXT;

-- Backfill from the most recent run of each workflow so existing failures are
-- visible right after the deploy.
UPDATE workflows w
SET last_run_status = latest.status,
	last_run_error = latest.error
FROM (
	SELECT DISTINCT ON (workflow_id) workflow_id, status, error
	FROM workflow_runs
	WHERE status IN ('success', 'failed', 'skipped')
	ORDER BY workflow_id, created_at DESC
) latest
WHERE latest.workflow_id = w.id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workflows DROP COLUMN IF EXISTS last_run_error;
ALTER TABLE workflows DROP COLUMN IF EXISTS last_run_status;
-- +goose StatementEnd
