-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS forms (
  id uuid PRIMARY KEY,
  deleted boolean DEFAULT false,
  created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP,
  workspace_id uuid NOT NULL,
  created_by_id uuid NOT NULL,
  title VARCHAR(50) NOT NULL,
  description VARCHAR(500) NOT NULL,
	form_body jsonb NOT NULL DEFAULT '[]'::jsonb,
  active boolean DEFAULT false,
	submit_text VARCHAR(50) DEFAULT 'Submit',
	cancel_text VARCHAR(50) DEFAULT 'Cancel',
  send_response_email boolean DEFAULT false,
  allow_anonymous_responses boolean DEFAULT true,
  allow_multiple_responses boolean DEFAULT false,
  first_viewed_at timestamp with time zone,
  logo_url text NOT NULL DEFAULT '',
  primary_color varchar(20) NOT NULL DEFAULT '',
  thank_you_message text NOT NULL DEFAULT '',
  redirect_url text NOT NULL DEFAULT '',
  max_responses integer NOT NULL DEFAULT 0,
  closes_at timestamp with time zone,
  one_response_per_email boolean NOT NULL DEFAULT false,
  allow_response_update boolean NOT NULL DEFAULT false,
  notification_rules jsonb NOT NULL DEFAULT '[]'::jsonb
);

ALTER TABLE ONLY forms ADD CONSTRAINT fk_forms_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY forms ADD CONSTRAINT fk_forms_created_by_user FOREIGN KEY (created_by_id) REFERENCES users(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS form_responses (
  id uuid PRIMARY KEY,
  form_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  created_by_id uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamp with time zone,
  deleted boolean NOT NULL DEFAULT false,
  device_ip text,
  single_response_user_id uuid,
  single_response_email text,
  answers jsonb NOT NULL DEFAULT '{}'::jsonb,
  answers_hash text,
  duplicate_of uuid,
  status text NOT NULL DEFAULT 'new',
  assignee_id uuid,
  notes jsonb NOT NULL DEFAULT '[]'::jsonb
);

ALTER TABLE ONLY form_responses ADD CONSTRAINT fk_form_responses_form FOREIGN KEY (form_id) REFERENCES forms(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY form_responses ADD CONSTRAINT fk_form_responses_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_form_responses_page ON form_responses (form_id, workspace_id, created_at DESC, id DESC) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_form_responses_workspace ON form_responses (workspace_id) WHERE deleted = false;
CREATE INDEX IF NOT EXISTS idx_form_responses_hash ON form_responses (form_id, workspace_id, answers_hash) WHERE answers_hash IS NOT NULL;
-- one live response per user/email
CREATE UNIQUE INDEX IF NOT EXISTS uq_form_responses_single_user ON form_responses (form_id, single_response_user_id) WHERE deleted = false AND single_response_user_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_form_responses_single_email ON form_responses (form_id, single_response_email) WHERE deleted = false AND single_response_email IS NOT NULL;

-- handlers read these booleans as *bool; a NULL (an API caller that omitted the field) panicked the public submit and the dashboard. Normalize the data; the columns stay nullable because the create/update contracts legitimately treat an omitted field as "leave it"
UPDATE forms SET active = false WHERE active IS NULL;
UPDATE forms SET allow_anonymous_responses = true WHERE allow_anonymous_responses IS NULL;
UPDATE forms SET allow_multiple_responses = false WHERE allow_multiple_responses IS NULL;
UPDATE forms SET deleted = false WHERE deleted IS NULL;

-- every list, count and dashboard query filters by workspace
CREATE INDEX IF NOT EXISTS idx_forms_workspace ON forms (workspace_id) WHERE deleted = false;

-- Resumable form drafts (formerly the MongoDB "form_drafts" collection).
CREATE TABLE IF NOT EXISTS form_drafts (
  id uuid PRIMARY KEY,
  form_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  draft_key text NOT NULL,
  response jsonb NOT NULL DEFAULT '{}'::jsonb,
  updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (form_id, workspace_id, draft_key)
);

CREATE INDEX IF NOT EXISTS form_drafts_updated_at ON form_drafts (updated_at);

-- One row per form and viewer (formerly the MongoDB "form_views" collection); repeats update the row.
CREATE TABLE IF NOT EXISTS form_views (
  id uuid PRIMARY KEY,
  form_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  viewer_key text NOT NULL,
  source text NOT NULL DEFAULT '',
  device text NOT NULL DEFAULT '',
  first_viewed_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_viewed_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (form_id, viewer_key)
);

CREATE INDEX IF NOT EXISTS form_views_last_viewed_at ON form_views (last_viewed_at);
CREATE INDEX IF NOT EXISTS form_views_workspace ON form_views (workspace_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS form_views CASCADE;
DROP TABLE IF EXISTS form_drafts CASCADE;
DROP INDEX IF EXISTS idx_forms_workspace;
DROP TABLE IF EXISTS form_responses;
DROP TABLE IF EXISTS forms CASCADE;
-- +goose StatementEnd
