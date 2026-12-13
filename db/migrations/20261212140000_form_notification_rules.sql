-- +goose Up
-- +goose StatementBegin
ALTER TABLE forms ADD COLUMN notification_rules jsonb NOT NULL DEFAULT '[]'::jsonb;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE forms DROP COLUMN notification_rules;
-- +goose StatementEnd
