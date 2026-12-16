-- +goose Up
-- Credits are whole units. bigint instead of numeric keeps every balance and
-- delta an integer in Go too, so money arithmetic never runs through float64.
-- Fractional data is refused rather than silently rounded: the rounding policy
-- is a product decision, not a migration side effect.
-- +goose StatementBegin
DO $$
DECLARE
  fractional integer;
BEGIN
  SELECT count(*) INTO fractional FROM (
    SELECT 1 FROM workspace_agent_policies WHERE pool_limit <> trunc(pool_limit) OR background_limit <> trunc(background_limit)
    UNION ALL
    SELECT 1 FROM user_allowances WHERE "limit" <> trunc("limit")
    UNION ALL
    SELECT 1 FROM credit_accounts WHERE "limit" <> trunc("limit") OR reserved <> trunc(reserved) OR used <> trunc(used)
    UNION ALL
    SELECT 1 FROM credit_ledger WHERE reserved_delta <> trunc(reserved_delta) OR used_delta <> trunc(used_delta)
    UNION ALL
    SELECT 1 FROM agent_runs WHERE credits_reserved <> trunc(credits_reserved) OR credits_settled <> trunc(credits_settled)
  ) rows_with_fractions;
  IF fractional > 0 THEN
    RAISE EXCEPTION 'fractional credit values exist (% rows); decide the rounding policy before migrating', fractional;
  END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE workspace_agent_policies ALTER COLUMN pool_limit TYPE bigint, ALTER COLUMN background_limit TYPE bigint;
ALTER TABLE user_allowances ALTER COLUMN "limit" TYPE bigint;
ALTER TABLE credit_accounts ALTER COLUMN "limit" TYPE bigint, ALTER COLUMN reserved TYPE bigint, ALTER COLUMN used TYPE bigint;
ALTER TABLE credit_ledger ALTER COLUMN reserved_delta TYPE bigint, ALTER COLUMN used_delta TYPE bigint;
ALTER TABLE agent_runs ALTER COLUMN credits_reserved TYPE bigint, ALTER COLUMN credits_settled TYPE bigint;

-- +goose Down
ALTER TABLE workspace_agent_policies ALTER COLUMN pool_limit TYPE numeric, ALTER COLUMN background_limit TYPE numeric;
ALTER TABLE user_allowances ALTER COLUMN "limit" TYPE numeric;
ALTER TABLE credit_accounts ALTER COLUMN "limit" TYPE numeric, ALTER COLUMN reserved TYPE numeric, ALTER COLUMN used TYPE numeric;
ALTER TABLE credit_ledger ALTER COLUMN reserved_delta TYPE numeric, ALTER COLUMN used_delta TYPE numeric;
ALTER TABLE agent_runs ALTER COLUMN credits_reserved TYPE numeric, ALTER COLUMN credits_settled TYPE numeric;
