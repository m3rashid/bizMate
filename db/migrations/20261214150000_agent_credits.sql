-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS credit_accounts (
  id uuid PRIMARY KEY,
  workspace_id uuid NOT NULL,
  user_id uuid,
  kind text NOT NULL CHECK (kind in ('pool', 'allowance', 'background')),
  period_start date NOT NULL,
  "limit" numeric NOT NULL DEFAULT 0 CHECK ("limit" >= 0),
  reserved numeric NOT NULL DEFAULT 0,
  used numeric NOT NULL DEFAULT 0,
  CHECK (reserved >= 0 AND used >= 0 AND reserved + used <= "limit")
);

-- one pool and one background account per workspace and period, one allowance
-- per user and period
CREATE UNIQUE INDEX IF NOT EXISTS credit_accounts_workspace_uniq
  ON credit_accounts (workspace_id, kind, period_start) WHERE user_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS credit_accounts_user_uniq
  ON credit_accounts (workspace_id, user_id, kind, period_start) WHERE user_id IS NOT NULL;

ALTER TABLE ONLY credit_accounts ADD CONSTRAINT fk_credit_accounts_workspace FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE;
ALTER TABLE ONLY credit_accounts ADD CONSTRAINT fk_credit_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- append-only journal of reserved and used deltas. The account balances are a
-- materialization of this journal and can always be reconciled from it.
CREATE TABLE IF NOT EXISTS credit_ledger (
  id uuid PRIMARY KEY,
  step_id uuid NOT NULL,
  account_id uuid NOT NULL,
  run_id uuid,
  action_id uuid,
  kind text NOT NULL CHECK (kind in ('reserve', 'settle', 'refund')),
  reserved_delta numeric NOT NULL DEFAULT 0,
  used_delta numeric NOT NULL DEFAULT 0,
  created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS credit_ledger_step_kind_uniq ON credit_ledger (step_id, account_id, kind);
-- a reservation is closed exactly once: settle or refund, never both
CREATE UNIQUE INDEX IF NOT EXISTS credit_ledger_final_uniq ON credit_ledger (step_id, account_id) WHERE kind in ('settle', 'refund');
CREATE INDEX IF NOT EXISTS credit_ledger_account_idx ON credit_ledger (account_id);

ALTER TABLE ONLY credit_ledger ADD CONSTRAINT fk_credit_ledger_account FOREIGN KEY (account_id) REFERENCES credit_accounts(id) ON DELETE CASCADE;
ALTER TABLE ONLY credit_ledger ADD CONSTRAINT fk_credit_ledger_run FOREIGN KEY (run_id) REFERENCES agent_runs(id) ON DELETE SET NULL;
ALTER TABLE ONLY credit_ledger ADD CONSTRAINT fk_credit_ledger_action FOREIGN KEY (action_id) REFERENCES agent_actions(id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS credit_ledger CASCADE;
DROP TABLE IF EXISTS credit_accounts CASCADE;
-- +goose StatementEnd
