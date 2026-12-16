-- +goose Up
-- +goose StatementBegin
-- answers are short-lived and were keyed by id alone, so any connection that
-- learned an id could overwrite or pre-empt another's answer. Unbound rows
-- cannot be trusted: drop them.
DELETE FROM agent_elicitation_answers;
ALTER TABLE agent_elicitation_answers ADD COLUMN connection_id uuid;
ALTER TABLE agent_elicitation_answers ALTER COLUMN connection_id SET NOT NULL;
ALTER TABLE agent_elicitation_answers DROP CONSTRAINT agent_elicitation_answers_pkey;
ALTER TABLE agent_elicitation_answers ADD PRIMARY KEY (id, connection_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM agent_elicitation_answers;
ALTER TABLE agent_elicitation_answers DROP CONSTRAINT agent_elicitation_answers_pkey;
ALTER TABLE agent_elicitation_answers ADD PRIMARY KEY (id);
ALTER TABLE agent_elicitation_answers DROP COLUMN connection_id;
-- +goose StatementEnd
