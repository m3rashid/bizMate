// Package credits owns the agent credit ledger: reservations against the
// workspace pool and a user's allowance, and their settlement or refund.
package credits

import (
	"context"
	"errors"
	"math"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrBudgetExhausted = errors.New("credit budget exhausted")

// CurrentPeriod is the first day of the current UTC month.
func CurrentPeriod() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func periodDate() pgtype.Date {
	return pgtype.Date{Time: CurrentPeriod(), Valid: true}
}

// ensureAccounts creates the pool and allowance accounts for the period if
// they do not exist and returns them. The allowance defaults to the pool limit
// until an admin sets a per-user allowance.
// Target says which sub-account a reservation draws from: a user's allowance
// or the workspace background bucket (scheduled runs).
type Target string

const (
	TargetUser       Target = "user"
	TargetBackground Target = "background"
)

func ensureAccounts(ctx context.Context, q *repository.Queries, workspaceID, userID uuid.UUID, period pgtype.Date, target Target) (repository.CreditAccount, repository.CreditAccount, error) {
	policy, err := q.GetWorkspaceAgentPolicy(ctx, workspaceID)
	if err != nil {
		return repository.CreditAccount{}, repository.CreditAccount{}, err
	}

	pool, err := q.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: workspaceID, PeriodStart: period})
	if errors.Is(err, pgx.ErrNoRows) {
		poolID, idErr := utils.GenerateUuidV7()
		if idErr != nil {
			return repository.CreditAccount{}, repository.CreditAccount{}, idErr
		}
		if err := q.InsertPoolAccount(ctx, repository.InsertPoolAccountParams{
			ID:          poolID,
			WorkspaceID: workspaceID,
			PeriodStart: period,
			Limit:       policy.PoolLimit,
		}); err != nil {
			return repository.CreditAccount{}, repository.CreditAccount{}, err
		}
		pool, err = q.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: workspaceID, PeriodStart: period})
	}
	if err != nil {
		return repository.CreditAccount{}, repository.CreditAccount{}, err
	}

	if target == TargetBackground {
		background, err := q.GetBackgroundAccount(ctx, repository.GetBackgroundAccountParams{WorkspaceID: workspaceID, PeriodStart: period})
		if errors.Is(err, pgx.ErrNoRows) {
			backgroundID, idErr := utils.GenerateUuidV7()
			if idErr != nil {
				return repository.CreditAccount{}, repository.CreditAccount{}, idErr
			}
			backgroundLimit, _ := policy.BackgroundLimit.Float64Value()
			if err := q.InsertBackgroundAccount(ctx, repository.InsertBackgroundAccountParams{
				ID:          backgroundID,
				WorkspaceID: workspaceID,
				PeriodStart: period,
				Limit:       backgroundLimit.Float64,
			}); err != nil {
				return repository.CreditAccount{}, repository.CreditAccount{}, err
			}
			background, err = q.GetBackgroundAccount(ctx, repository.GetBackgroundAccountParams{WorkspaceID: workspaceID, PeriodStart: period})
		}
		if err != nil {
			return repository.CreditAccount{}, repository.CreditAccount{}, err
		}
		return pool, background, nil
	}

	allowanceLimit := policy.PoolLimit
	if allowance, err := q.GetUserAllowance(ctx, repository.GetUserAllowanceParams{
		WorkspaceID: workspaceID,
		UserID:      userID,
		PeriodStart: period,
	}); err == nil {
		allowanceLimit = allowance.Limit
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return repository.CreditAccount{}, repository.CreditAccount{}, err
	}

	allowance, err := q.GetAllowanceAccount(ctx, repository.GetAllowanceAccountParams{
		WorkspaceID: workspaceID,
		UserID:      pgtype.UUID{Bytes: userID, Valid: true},
		PeriodStart: period,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		allowanceID, idErr := utils.GenerateUuidV7()
		if idErr != nil {
			return repository.CreditAccount{}, repository.CreditAccount{}, idErr
		}
		if err := q.InsertAllowanceAccount(ctx, repository.InsertAllowanceAccountParams{
			ID:          allowanceID,
			WorkspaceID: workspaceID,
			UserID:      pgtype.UUID{Bytes: userID, Valid: true},
			PeriodStart: period,
			Limit:       allowanceLimit,
		}); err != nil {
			return repository.CreditAccount{}, repository.CreditAccount{}, err
		}
		allowance, err = q.GetAllowanceAccount(ctx, repository.GetAllowanceAccountParams{
			WorkspaceID: workspaceID,
			UserID:      pgtype.UUID{Bytes: userID, Valid: true},
			PeriodStart: period,
		})
	}
	if err != nil {
		return repository.CreditAccount{}, repository.CreditAccount{}, err
	}
	return pool, allowance, nil
}

// Reserve locks the pool and the user's allowance and reserves amount on both.
// It returns the step id used to settle or refund the reservation. A zero
// amount is a no-op.
func Reserve(ctx context.Context, workspaceID, userID, runID, actionID uuid.UUID, amount float64) (uuid.UUID, error) {
	return ReserveFor(ctx, workspaceID, userID, runID, actionID, amount, TargetUser)
}

// ReserveFor reserves against the pool plus either the user's allowance or the
// workspace background bucket.
func ReserveFor(ctx context.Context, workspaceID, userID, runID, actionID uuid.UUID, amount float64, target Target) (uuid.UUID, error) {
	if amount <= 0 {
		return uuid.Nil, nil
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(pgConn).WithTx(tx)

	period := periodDate()
	pool, account, err := ensureAccounts(ctx, q, workspaceID, userID, period, target)
	if err != nil {
		return uuid.Nil, err
	}

	// a background run is charged to the workspace background bucket only
	// (TRD 8); every other run touches the user allowance and the pool
	chargeable := []repository.CreditAccount{pool, account}
	if target == TargetBackground {
		chargeable = []repository.CreditAccount{account}
	}
	accountIDs := make([]uuid.UUID, 0, len(chargeable))
	for _, row := range chargeable {
		accountIDs = append(accountIDs, row.ID)
	}
	accounts, err := q.LockCreditAccounts(ctx, accountIDs)
	if err != nil {
		return uuid.Nil, err
	}
	if len(accounts) != len(accountIDs) {
		return uuid.Nil, ErrBudgetExhausted
	}

	// both rows are locked in id order; a failure on either rolls back both
	for _, accountID := range accountIDs {
		if _, err := q.ReserveCreditAccount(ctx, repository.ReserveCreditAccountParams{Amount: amount, ID: accountID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, ErrBudgetExhausted
			}
			return uuid.Nil, err
		}
	}

	stepID := uuid.New()
	for _, accountID := range accountIDs {
		if _, err := q.InsertCreditLedgerEntry(ctx, repository.InsertCreditLedgerEntryParams{
			ID:            uuid.New(),
			StepID:        stepID,
			AccountID:     accountID,
			RunID:         optionalUUID(runID),
			ActionID:      optionalUUID(actionID),
			Kind:          "reserve",
			ReservedDelta: amount,
		}); err != nil {
			return uuid.Nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return stepID, nil
}

// Settle closes a reservation with the actual cost. It is idempotent: a step
// that is already settled or refunded is a no-op.
func Settle(ctx context.Context, stepID uuid.UUID, actual float64) error {
	return closeReservation(ctx, stepID, "settle", actual)
}

// Refund releases a reservation without charging anything.
func Refund(ctx context.Context, stepID uuid.UUID) error {
	return closeReservation(ctx, stepID, "refund", 0)
}

func closeReservation(ctx context.Context, stepID uuid.UUID, kind string, actual float64) error {
	if stepID == uuid.Nil {
		return nil
	}
	if actual < 0 {
		actual = 0
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := repository.New(pgConn).WithTx(tx)

	// serialize settle and refund for one step: the check below and the write
	// must not interleave
	if _, err := q.LockCreditLedgerEntriesForStep(ctx, stepID); err != nil {
		return err
	}
	done, err := q.HasFinalLedgerEntry(ctx, stepID)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	entries, err := q.ListReserveLedgerEntries(ctx, stepID)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}

	for _, entry := range entries {
		// never settle above the reservation: the account invariant is checked at reserve time
		usedAmount := actual
		if usedAmount > entry.ReservedDelta {
			usedAmount = entry.ReservedDelta
		}
		if kind == "settle" {
			if err := q.SettleCreditAccount(ctx, repository.SettleCreditAccountParams{
				ReservedAmount: entry.ReservedDelta,
				UsedAmount:     usedAmount,
				ID:             entry.AccountID,
			}); err != nil {
				return err
			}
		} else {
			if err := q.RefundCreditAccount(ctx, repository.RefundCreditAccountParams{
				ReservedAmount: entry.ReservedDelta,
				ID:             entry.AccountID,
			}); err != nil {
				return err
			}
		}

		if _, err := q.InsertCreditLedgerEntry(ctx, repository.InsertCreditLedgerEntryParams{
			ID:            uuid.New(),
			StepID:        stepID,
			AccountID:     entry.AccountID,
			RunID:         entry.RunID,
			ActionID:      entry.ActionID,
			Kind:          kind,
			ReservedDelta: -entry.ReservedDelta,
			UsedDelta:     usedAmount,
		}); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// ReleaseStaleReservations refunds reservations whose step never settled
// (a worker crash between reserve and settle). Without it that budget is
// consumed forever. It returns how many reservations were released.
func ReleaseStaleReservations(ctx context.Context) (int, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return 0, err
	}
	q := repository.New(pgConn)

	entries, err := q.ListOpenReservations(ctx, repository.ListOpenReservationsParams{
		CreatedAt: pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true},
		Limit:     100,
	})
	if err != nil {
		return 0, err
	}

	released := 0
	for _, entry := range entries {
		tx, err := pgConn.Begin(ctx)
		if err != nil {
			return released, err
		}
		tq := q.WithTx(tx)

		// the account lock serializes two reapers working on the same step
		if _, err := tq.GetCreditAccountForUpdate(ctx, entry.AccountID); err != nil {
			tx.Rollback(ctx)
			continue
		}
		done, err := tq.HasFinalLedgerEntry(ctx, entry.StepID)
		if err != nil || done {
			tx.Rollback(ctx)
			continue
		}
		if _, err := tq.InsertCreditLedgerEntry(ctx, repository.InsertCreditLedgerEntryParams{
			ID:            uuid.New(),
			StepID:        entry.StepID,
			AccountID:     entry.AccountID,
			RunID:         entry.RunID,
			ActionID:      entry.ActionID,
			Kind:          "refund",
			ReservedDelta: -entry.ReservedDelta,
		}); err != nil {
			tx.Rollback(ctx)
			continue
		}
		if err := tq.RefundCreditAccount(ctx, repository.RefundCreditAccountParams{
			ReservedAmount: entry.ReservedDelta,
			ID:             entry.AccountID,
		}); err != nil {
			tx.Rollback(ctx)
			continue
		}
		if err := tx.Commit(ctx); err != nil {
			return released, err
		}
		released++
	}
	return released, nil
}

func optionalUUID(id uuid.UUID) pgtype.UUID {
	if id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

// Drift is one account whose materialized balance disagrees with its ledger.
type Drift struct {
	AccountID        uuid.UUID
	Reserved         float64
	Used             float64
	ExpectedReserved float64
	ExpectedUsed     float64
}

// Reconcile compares every account with the sum of its ledger entries.
func Reconcile(ctx context.Context) ([]Drift, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, err
	}
	q := repository.New(pgConn)

	accounts, err := q.ListCreditAccounts(ctx)
	if err != nil {
		return nil, err
	}
	totals, err := q.ListCreditLedgerTotals(ctx)
	if err != nil {
		return nil, err
	}

	expected := map[uuid.UUID]struct{ reserved, used float64 }{}
	for _, total := range totals {
		expected[total.AccountID] = struct{ reserved, used float64 }{reserved: total.ReservedDelta, used: total.UsedDelta}
	}

	drift := []Drift{}
	for _, account := range accounts {
		want := expected[account.ID]
		if math.Abs(account.Reserved-want.reserved) > 1e-6 || math.Abs(account.Used-want.used) > 1e-6 {
			drift = append(drift, Drift{
				AccountID:        account.ID,
				Reserved:         account.Reserved,
				Used:             account.Used,
				ExpectedReserved: want.reserved,
				ExpectedUsed:     want.used,
			})
		}
	}
	return drift, nil
}
