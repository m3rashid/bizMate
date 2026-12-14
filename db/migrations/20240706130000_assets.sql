-- +goose Up
-- +goose StatementBegin
-- One row per uploaded file anywhere in the app. The bytes live in S3 under
-- object_key; consumers reference the row from their own records.
CREATE TABLE IF NOT EXISTS assets (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  created_by_id uuid,
  object_key text NOT NULL UNIQUE,
  name VARCHAR(255) NOT NULL,
  content_type VARCHAR(150) NOT NULL DEFAULT 'application/octet-stream',
  size bigint NOT NULL DEFAULT 0,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  -- null once the asset is attached to a response or attachment;
  -- a pending or draft asset expires so abandoned uploads cannot grow storage forever
  expires_at timestamp with time zone,
  -- S3 key of the generated thumbnail jpg; null until the thumbnail worker
  -- has produced one, and forever for types we cannot render
  thumbnail_key text
);

ALTER TABLE ONLY assets ADD CONSTRAINT fk_assets_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY assets ADD CONSTRAINT fk_assets_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS assets_workspace_idx ON assets (workspace_id);
CREATE INDEX IF NOT EXISTS assets_expires_idx ON assets (expires_at) WHERE expires_at IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS assets CASCADE;
-- +goose StatementEnd
