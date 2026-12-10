-- +goose Up
-- +goose StatementBegin
-- A saved view is one user's named filter set for the task list.
CREATE TABLE IF NOT EXISTS task_saved_views (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  user_id uuid NOT NULL,
  name VARCHAR(100) NOT NULL,
  filters TEXT NOT NULL DEFAULT '{}',
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY task_saved_views ADD CONSTRAINT fk_task_saved_views_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_saved_views ADD CONSTRAINT fk_task_saved_views_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_task_saved_views_user ON task_saved_views (user_id, workspace_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS task_saved_views;
-- +goose StatementEnd
