-- +goose Up
-- +goose StatementBegin
-- the object that fired the trigger (form response, task, calendar event,
-- invite...), so a run links back to its source. Text because form responses
-- are Mongo ObjectID hex while the rest are UUIDs.
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS source_type varchar(30);
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS source_id text;

CREATE INDEX IF NOT EXISTS idx_workflow_runs_source ON workflow_runs (workspace_id, source_type, source_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_workflow_runs_source;
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS source_id;
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS source_type;
-- +goose StatementEnd
