-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS projects (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  name VARCHAR(150) NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  status VARCHAR(20) NOT NULL DEFAULT 'active',
  target_date timestamp with time zone,
  created_by_id uuid NOT NULL,
  updated_by_id uuid,
  deleted boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY projects ADD CONSTRAINT fk_projects_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY projects ADD CONSTRAINT fk_projects_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY projects ADD CONSTRAINT fk_projects_updated_by_user FOREIGN KEY (updated_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY projects ADD CONSTRAINT chk_projects_status CHECK (status IN ('active', 'paused', 'completed', 'archived'));

CREATE INDEX IF NOT EXISTS idx_projects_workspace ON projects (workspace_id, deleted);

CREATE TABLE IF NOT EXISTS project_members (
  project_id uuid NOT NULL,
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  PRIMARY KEY (project_id, user_id)
);

ALTER TABLE ONLY project_members ADD CONSTRAINT fk_project_members_project FOREIGN KEY (project_id) REFERENCES projects(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY project_members ADD CONSTRAINT fk_project_members_user_workspace FOREIGN KEY (user_id, workspace_id) REFERENCES users_workspaces_relation(user_id, workspace_id) ON UPDATE CASCADE ON DELETE CASCADE;

-- a task keeps existing without its project
ALTER TABLE ONLY tasks ADD CONSTRAINT fk_tasks_project FOREIGN KEY (project_id) REFERENCES projects(id) ON UPDATE CASCADE ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE ONLY tasks DROP CONSTRAINT fk_tasks_project;
DROP TABLE IF EXISTS project_members;
DROP TABLE IF EXISTS projects;
-- +goose StatementEnd
