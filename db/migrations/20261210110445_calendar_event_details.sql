-- +goose Up
-- +goose StatementBegin
ALTER TABLE calendar_event
	ADD COLUMN location VARCHAR(255),
	ADD COLUMN is_all_day boolean NOT NULL DEFAULT false,
	ADD COLUMN color VARCHAR(20);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE calendar_event
	DROP COLUMN location,
	DROP COLUMN is_all_day,
	DROP COLUMN color;
-- +goose StatementEnd
