-- +goose Up
-- +goose StatementBegin
-- One row per task, user and reminder kind: a due-soon or overdue notice is
-- sent once, and a changed due date clears the rows so it can be sent again.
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS task_reminder_log;
-- +goose StatementEnd
