-- +goose Up
-- +goose StatementBegin
-- One row per uploaded file anywhere in the app. The bytes live in S3 under
-- object_key; consumers reference the row (task_attachments.asset_id, form
-- answers) instead of storing their own copies.
CREATE TABLE IF NOT EXISTS assets (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  created_by_id uuid,
  form_id uuid,
  object_key text NOT NULL UNIQUE,
  name VARCHAR(255) NOT NULL,
  content_type VARCHAR(150) NOT NULL DEFAULT 'application/octet-stream',
  size bigint NOT NULL DEFAULT 0,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  -- null once the asset is attached to a response or attachment; a pending or
  -- draft asset expires so abandoned uploads cannot grow storage forever
  expires_at timestamp with time zone
);

ALTER TABLE ONLY assets ADD CONSTRAINT fk_assets_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY assets ADD CONSTRAINT fk_assets_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE SET NULL;
ALTER TABLE ONLY assets ADD CONSTRAINT fk_assets_form FOREIGN KEY (form_id) REFERENCES forms(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS assets_workspace_idx ON assets (workspace_id);
CREATE INDEX IF NOT EXISTS assets_form_idx ON assets (form_id);
CREATE INDEX IF NOT EXISTS assets_expires_idx ON assets (expires_at) WHERE expires_at IS NOT NULL;

-- asset_id is the new pointer. The legacy columns stay for rows created before
-- this migration (their bytes are still in Mongo), so no attachment is lost;
-- new rows leave file_id null and fill the metadata from the asset.
ALTER TABLE task_attachments ADD COLUMN asset_id uuid;
ALTER TABLE task_attachments ALTER COLUMN file_id DROP NOT NULL;
ALTER TABLE ONLY task_attachments ADD CONSTRAINT fk_task_attachments_asset FOREIGN KEY (asset_id) REFERENCES assets(id) ON UPDATE CASCADE ON DELETE CASCADE;
-- one attachment per asset: the same upload cannot be claimed twice
CREATE UNIQUE INDEX IF NOT EXISTS task_attachments_asset_idx ON task_attachments (asset_id) WHERE asset_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE task_attachments DROP CONSTRAINT IF EXISTS fk_task_attachments_asset;
-- asset-backed rows have no legacy pointer and are useless without the assets
-- table, so they go before file_id becomes required again
DELETE FROM task_attachments WHERE file_id IS NULL;
ALTER TABLE task_attachments DROP COLUMN IF EXISTS asset_id;
ALTER TABLE task_attachments ALTER COLUMN file_id SET NOT NULL;
DROP TABLE IF EXISTS assets CASCADE;
-- +goose StatementEnd
