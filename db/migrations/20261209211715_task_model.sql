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
  source_id uuid,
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
  file_id TEXT NOT NULL,
  created_by_id uuid NOT NULL,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE ONLY task_attachments ADD CONSTRAINT fk_task_attachments_task FOREIGN KEY (task_id) REFERENCES tasks(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY task_attachments ADD CONSTRAINT fk_task_attachments_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS task_attachments;
DROP TABLE IF EXISTS task_comments;
DROP TABLE IF EXISTS task_checklist_items;
DROP TABLE IF EXISTS task_label_relations;
DROP TABLE IF EXISTS task_labels;
DROP TABLE IF EXISTS task_assignees;
DROP TABLE IF EXISTS tasks;
-- +goose StatementEnd
