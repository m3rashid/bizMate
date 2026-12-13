-- +goose Up
-- +goose StatementBegin
-- one notification per threshold instead of one per failure
ALTER TABLE workflows ADD COLUMN IF NOT EXISTS consecutive_failures integer NOT NULL DEFAULT 0;
-- guards against counting the same run twice when parallel graph nodes finish together
ALTER TABLE workflow_runs ADD COLUMN IF NOT EXISTS outcome_recorded boolean NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workflow_runs DROP COLUMN IF EXISTS outcome_recorded;
ALTER TABLE workflows DROP COLUMN IF EXISTS consecutive_failures;
-- +goose StatementEnd
