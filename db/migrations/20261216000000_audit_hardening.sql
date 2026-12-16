-- +goose Up
-- +goose StatementBegin

-- forms: handlers read these booleans as *bool; a NULL (an API caller that
-- omitted the field) panicked the public submit and the dashboard. Normalize
-- the data; the columns stay nullable because the create/update contracts
-- legitimately treat an omitted field as "leave it".
UPDATE forms SET active = false WHERE active IS NULL;
UPDATE forms SET allow_anonymous_responses = true WHERE allow_anonymous_responses IS NULL;
UPDATE forms SET allow_multiple_responses = false WHERE allow_multiple_responses IS NULL;
UPDATE forms SET deleted = false WHERE deleted IS NULL;

-- forms: every list, count and dashboard query filters by workspace
CREATE INDEX IF NOT EXISTS idx_forms_workspace ON forms (workspace_id) WHERE deleted = false;

-- permission checks run on the auth hot path; the composite PKs start at
-- user_id/role_id, so these lookups seq-scanned
CREATE INDEX IF NOT EXISTS idx_users_workspaces_workspace ON users_workspaces_relation (workspace_id, user_id) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_roles_users_user ON roles_users_relation (user_id, workspace_id);
CREATE INDEX IF NOT EXISTS idx_bare_permissions_user ON bare_permissions (user_id, workspace_id);
CREATE INDEX IF NOT EXISTS idx_roles_workspace ON roles (workspace_id);

-- task children: opening one task scanned whole tables
CREATE INDEX IF NOT EXISTS idx_task_checklist_task ON task_checklist_items (task_id);
CREATE INDEX IF NOT EXISTS idx_task_comments_task ON task_comments (task_id, created_at);
CREATE INDEX IF NOT EXISTS idx_task_attachments_task ON task_attachments (task_id);
CREATE INDEX IF NOT EXISTS idx_task_assignees_user ON task_assignees (user_id, task_id);
CREATE INDEX IF NOT EXISTS idx_task_label_relations_workspace ON task_label_relations (workspace_id);

-- calendar: range queries filter by workspace, children are looked up by event
CREATE INDEX IF NOT EXISTS idx_calendar_event_workspace ON calendar_event (workspace_id, start_time) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_calendar_event_participants_event ON calendar_event_participants (event_id);
CREATE INDEX IF NOT EXISTS idx_calendar_event_exceptions_event ON calendar_event_exceptions (event_id);
-- two concurrent saves could insert the same invite twice
DELETE FROM calendar_event_invites a USING calendar_event_invites b
	WHERE a.ctid < b.ctid AND a.event_id = b.event_id AND a.user_id = b.user_id;
CREATE UNIQUE INDEX IF NOT EXISTS uq_calendar_event_invites_event_user ON calendar_event_invites (event_id, user_id);
CREATE INDEX IF NOT EXISTS idx_calendar_event_invites_event ON calendar_event_invites (event_id);

-- workspace_invites referenced nothing: orphans survived workspace deletion
ALTER TABLE workspace_invites
	ADD CONSTRAINT fk_workspace_invites_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE NOT VALID,
	ADD CONSTRAINT fk_workspace_invites_created_by FOREIGN KEY (created_by_id) REFERENCES users(id) ON DELETE CASCADE NOT VALID;
CREATE INDEX IF NOT EXISTS idx_workspace_invites_workspace ON workspace_invites (workspace_id, created_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_workspace_invites_workspace;
ALTER TABLE workspace_invites DROP CONSTRAINT IF EXISTS fk_workspace_invites_created_by;
ALTER TABLE workspace_invites DROP CONSTRAINT IF EXISTS fk_workspace_invites_workspace;
DROP INDEX IF EXISTS idx_calendar_event_invites_event;
DROP INDEX IF EXISTS uq_calendar_event_invites_event_user;
DROP INDEX IF EXISTS idx_calendar_event_exceptions_event;
DROP INDEX IF EXISTS idx_calendar_event_participants_event;
DROP INDEX IF EXISTS idx_calendar_event_workspace;
DROP INDEX IF EXISTS idx_task_label_relations_workspace;
DROP INDEX IF EXISTS idx_task_assignees_user;
DROP INDEX IF EXISTS idx_task_attachments_task;
DROP INDEX IF EXISTS idx_task_comments_task;
DROP INDEX IF EXISTS idx_task_checklist_task;
DROP INDEX IF EXISTS idx_roles_workspace;
DROP INDEX IF EXISTS idx_bare_permissions_user;
DROP INDEX IF EXISTS idx_roles_users_user;
DROP INDEX IF EXISTS idx_users_workspaces_workspace;
DROP INDEX IF EXISTS idx_forms_workspace;
-- +goose StatementEnd
