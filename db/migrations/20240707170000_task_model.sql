-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS tasks (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  project_id uuid,
  parent_id uuid,
  title VARCHAR(200) NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  status VARCHAR(20) NOT NULL DEFAULT 'todo',
  priority smallint NOT NULL DEFAULT 0,
  due_date timestamp with time zone,
  source_type VARCHAR(30) NOT NULL DEFAULT 'manual',
  -- provenance can point at a form response (Mongo ObjectID hex), a calendar event (uuid) or a workflow id, so the column holds any of them
  source_id text,
  created_by_id uuid NOT NULL,
  updated_by_id uuid,
  deleted boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY tasks ADD CONSTRAINT fk_tasks_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY tasks ADD CONSTRAINT fk_tasks_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY tasks ADD CONSTRAINT fk_tasks_updated_by_user FOREIGN KEY (updated_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY tasks ADD CONSTRAINT fk_tasks_parent FOREIGN KEY (parent_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY tasks ADD CONSTRAINT chk_tasks_status CHECK (status IN ('todo', 'in_progress', 'done', 'canceled'));
ALTER TABLE ONLY tasks ADD CONSTRAINT chk_tasks_priority CHECK (priority BETWEEN 0 AND 4);

CREATE INDEX IF NOT EXISTS idx_tasks_workspace ON tasks (workspace_id, deleted);
CREATE INDEX IF NOT EXISTS idx_tasks_workspace_status ON tasks (workspace_id, status) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_tasks_workspace_project ON tasks (workspace_id, project_id) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_tasks_workspace_due ON tasks (workspace_id, due_date) WHERE deleted = false AND due_date IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_tasks_parent ON tasks (parent_id) WHERE deleted = false;

CREATE TABLE IF NOT EXISTS task_assignees (
  task_id uuid NOT NULL,
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  PRIMARY KEY (task_id, user_id)
);

ALTER TABLE ONLY task_assignees ADD CONSTRAINT fk_task_assignees_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_assignees ADD CONSTRAINT fk_task_assignees_user_workspace FOREIGN KEY (user_id, workspace_id) REFERENCES users_workspaces_relation(user_id, workspace_id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS task_labels (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  name VARCHAR(50) NOT NULL,
  color VARCHAR(20) NOT NULL DEFAULT '',
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY task_labels ADD CONSTRAINT fk_task_labels_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_labels ADD CONSTRAINT uq_task_labels_workspace_name UNIQUE (workspace_id, name);

CREATE TABLE IF NOT EXISTS task_label_relations (
  task_id uuid NOT NULL,
  label_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  PRIMARY KEY (task_id, label_id)
);

ALTER TABLE ONLY task_label_relations ADD CONSTRAINT fk_task_label_relations_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_label_relations ADD CONSTRAINT fk_task_label_relations_label FOREIGN KEY (label_id) REFERENCES task_labels(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS task_checklist_items (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  text VARCHAR(500) NOT NULL,
  done boolean NOT NULL DEFAULT false,
  position integer NOT NULL DEFAULT 0,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY task_checklist_items ADD CONSTRAINT fk_task_checklist_items_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS task_comments (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  body TEXT NOT NULL,
  created_by_id uuid NOT NULL,
  deleted boolean NOT NULL DEFAULT false,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY task_comments ADD CONSTRAINT fk_task_comments_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_comments ADD CONSTRAINT fk_task_comments_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS task_attachments (
  id uuid PRIMARY KEY,
  task_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  name VARCHAR(255) NOT NULL,
  content_type VARCHAR(150) NOT NULL DEFAULT 'application/octet-stream',
  size bigint NOT NULL DEFAULT 0,
  asset_id uuid NOT NULL,
  created_by_id uuid NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY task_attachments ADD CONSTRAINT fk_task_attachments_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_attachments ADD CONSTRAINT fk_task_attachments_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

ALTER TABLE ONLY task_attachments ADD CONSTRAINT fk_task_attachments_asset FOREIGN KEY (asset_id) REFERENCES assets(id) ON UPDATE CASCADE ON DELETE CASCADE;
-- one attachment per asset: the same upload cannot be claimed twice
CREATE UNIQUE INDEX IF NOT EXISTS task_attachments_asset_idx ON task_attachments (asset_id);

-- One row per task, user and reminder kind: a due-soon or overdue notice is sent once, and a changed due date clears the rows so it can be sent again
CREATE TABLE IF NOT EXISTS task_reminder_log (
  task_id uuid NOT NULL,
  user_id uuid NOT NULL,
  kind VARCHAR(20) NOT NULL,
  sent_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (task_id, user_id, kind)
);

ALTER TABLE ONLY task_reminder_log ADD CONSTRAINT fk_task_reminder_log_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_reminder_log ADD CONSTRAINT fk_task_reminder_log_user FOREIGN KEY (user_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

-- the reminder worker scans every workspace by due date
CREATE INDEX IF NOT EXISTS idx_tasks_due_open ON tasks (due_date) WHERE deleted = false AND due_date IS NOT NULL;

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

-- task children: opening one task scanned whole tables
CREATE INDEX IF NOT EXISTS idx_task_checklist_task ON task_checklist_items (task_id);
CREATE INDEX IF NOT EXISTS idx_task_comments_task ON task_comments (task_id, created_at);
CREATE INDEX IF NOT EXISTS idx_task_attachments_task ON task_attachments (task_id);
CREATE INDEX IF NOT EXISTS idx_task_assignees_user ON task_assignees (user_id, task_id);
CREATE INDEX IF NOT EXISTS idx_task_label_relations_workspace ON task_label_relations (workspace_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_task_label_relations_workspace;
DROP INDEX IF EXISTS idx_task_assignees_user;
DROP INDEX IF EXISTS idx_task_attachments_task;
DROP INDEX IF EXISTS idx_task_comments_task;
DROP INDEX IF EXISTS idx_task_checklist_task;
ALTER TABLE ONLY tasks DROP CONSTRAINT fk_tasks_project;
DROP TABLE IF EXISTS project_members;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS task_saved_views;
DROP TABLE IF EXISTS task_reminder_log;
DROP TABLE IF EXISTS task_attachments;
DROP TABLE IF EXISTS task_comments;
DROP TABLE IF EXISTS task_checklist_items;
DROP TABLE IF EXISTS task_label_relations;
DROP TABLE IF EXISTS task_labels;
DROP TABLE IF EXISTS task_assignees;
DROP TABLE IF EXISTS tasks;
-- +goose StatementEnd
