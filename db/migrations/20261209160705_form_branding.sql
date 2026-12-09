-- +goose Up
-- +goose StatementBegin
ALTER TABLE forms ADD COLUMN logo_url text NOT NULL DEFAULT '';
ALTER TABLE forms ADD COLUMN primary_color varchar(20) NOT NULL DEFAULT '';
ALTER TABLE forms ADD COLUMN thank_you_message text NOT NULL DEFAULT '';
ALTER TABLE forms ADD COLUMN redirect_url text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE forms DROP COLUMN logo_url;
ALTER TABLE forms DROP COLUMN primary_color;
ALTER TABLE forms DROP COLUMN thank_you_message;
ALTER TABLE forms DROP COLUMN redirect_url;
-- +goose StatementEnd
