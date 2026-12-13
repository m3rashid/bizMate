-- +goose Up
-- +goose StatementBegin
-- draft holds the unpublished definition (empty object = no draft); every
-- publish or rollback appends an immutable version row.
ALTER TABLE workflows ADD COLUMN IF NOT EXISTS draft jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE IF NOT EXISTS workflow_versions (
  id uuid PRIMARY KEY,
  workflow_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  definition jsonb NOT NULL,
  created_by_id uuid NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY workflow_versions ADD CONSTRAINT fk_workflow_versions_workflow FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_versions ADD CONSTRAINT fk_workflow_versions_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY workflow_versions ADD CONSTRAINT fk_workflow_versions_created_by FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_workflow_versions_workflow ON workflow_versions (workflow_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS workflow_versions;
ALTER TABLE workflows DROP COLUMN IF EXISTS draft;
-- +goose StatementEnd
