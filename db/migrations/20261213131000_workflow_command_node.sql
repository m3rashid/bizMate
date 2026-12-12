-- +goose Up
-- +goose StatementBegin
-- graph nodes have no action index; the node id identifies the command instead
ALTER TABLE workflow_commands ADD COLUMN IF NOT EXISTS node_id text;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workflow_commands DROP COLUMN IF EXISTS node_id;
-- +goose StatementEnd
