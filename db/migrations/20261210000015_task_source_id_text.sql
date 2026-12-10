-- +goose Up
-- +goose StatementBegin
-- provenance can point at a form response (Mongo ObjectID hex), a calendar
-- event (uuid) or a workflow id, so the column must hold any of them
ALTER TABLE tasks ALTER COLUMN source_id TYPE text USING source_id::text;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE tasks ALTER COLUMN source_id TYPE uuid USING source_id::uuid;
-- +goose StatementEnd
