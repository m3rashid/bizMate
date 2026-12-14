-- +goose Up
-- +goose StatementBegin
ALTER TABLE workspace_agent_policies
  ADD COLUMN IF NOT EXISTS background_enabled boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS background_limit numeric NOT NULL DEFAULT 0 CHECK (background_limit >= 0);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE workspace_agent_policies
  DROP COLUMN IF EXISTS background_enabled,
  DROP COLUMN IF EXISTS background_limit;
-- +goose StatementEnd
