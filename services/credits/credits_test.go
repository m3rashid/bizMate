package credits

import (
	"context"
	"errors"
	"math/big"
	"os"
	"sync"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

// TestReserveNeverOvershoots runs concurrent reservations against the real
// schema: the pool must never be over-committed, and settle/refund must leave
// the account reconciled with its ledger.
func TestReserveNeverOvershoots(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	if _, err := env.Queries.UpsertWorkspaceAgentPolicy(ctx, repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID:          env.Workspace.ID,
		Enabled:              true,
		ExternalPolicy:       "allowlist",
		ForbiddenObjectTypes: []byte("[]"),
		ApprovalFloor:        []byte("[]"),
		PoolLimit:            1000,
		PeriodStart:          pgtype.Date{Time: CurrentPeriod(), Valid: true},
		BackgroundLimit:      pgtype.Numeric{Int: big.NewInt(1000), Valid: true},
	}); err != nil {
		t.Fatalf("policy: %v", err)
	}

	const workers = 50
	const amount = 100

	var wg sync.WaitGroup
	var mu sync.Mutex
	stepIDs := []uuid.UUID{}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stepID, err := ReserveFor(ctx, env.Workspace.ID, env.User.ID, uuid.Nil, uuid.Nil, amount, TargetUser)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				stepIDs = append(stepIDs, stepID)
			case errors.Is(err, ErrBudgetExhausted):
				// expected once the pool is full
			default:
				t.Errorf("unexpected reserve error: %v", err)
			}
		}()
	}
	wg.Wait()

	if len(stepIDs) != 10 {
		t.Fatalf("successful reservations = %d, want exactly 10 for a 1000 pool at 100 each", len(stepIDs))
	}

	period := periodDate()
	pool, err := env.Queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: env.Workspace.ID, PeriodStart: period})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	if pool.Reserved != 1000 || pool.Used != 0 {
		t.Fatalf("pool reserved/used = %v/%v, want 1000/0", pool.Reserved, pool.Used)
	}

	if err := Settle(ctx, stepIDs[0], 40); err != nil {
		t.Fatalf("settle: %v", err)
	}
	// idempotent
	if err := Settle(ctx, stepIDs[0], 40); err != nil {
		t.Fatalf("second settle: %v", err)
	}
	if err := Refund(ctx, stepIDs[1]); err != nil {
		t.Fatalf("refund: %v", err)
	}

	pool, err = env.Queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: env.Workspace.ID, PeriodStart: period})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	if pool.Reserved != 800 || pool.Used != 40 {
		t.Fatalf("pool reserved/used = %v/%v, want 800/40", pool.Reserved, pool.Used)
	}

	// background runs draw the background bucket, never the user allowance
	if _, err := ReserveFor(ctx, env.Workspace.ID, env.User.ID, uuid.Nil, uuid.Nil, 50, TargetBackground); err != nil {
		t.Fatalf("background reserve: %v", err)
	}
	background, err := env.Queries.GetBackgroundAccount(ctx, repository.GetBackgroundAccountParams{WorkspaceID: env.Workspace.ID, PeriodStart: period})
	if err != nil {
		t.Fatalf("background account: %v", err)
	}
	if background.Reserved != 50 {
		t.Fatalf("background reserved = %v, want 50", background.Reserved)
	}
	allowance, err := env.Queries.GetAllowanceAccount(ctx, repository.GetAllowanceAccountParams{
		WorkspaceID: env.Workspace.ID,
		UserID:      pgtype.UUID{Bytes: env.User.ID, Valid: true},
		PeriodStart: period,
	})
	if err != nil {
		t.Fatalf("allowance: %v", err)
	}
	if allowance.Reserved != 800 {
		t.Fatalf("allowance reserved = %v, want 800 (background must not touch it)", allowance.Reserved)
	}
	pool, err = env.Queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: env.Workspace.ID, PeriodStart: period})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	if pool.Reserved != 800 {
		t.Fatalf("pool reserved = %v, want 800 (background must not touch it)", pool.Reserved)
	}

	drift, err := Reconcile(ctx)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(drift) != 0 {
		t.Fatalf("ledger drift: %+v", drift)
	}
}

// A worker crash between reserve and settle must not consume budget forever.
func TestStaleReservationsAreReleased(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	stepID, err := ReserveFor(ctx, env.Workspace.ID, env.User.ID, uuid.Nil, uuid.Nil, 10, TargetUser)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	period := periodDate()
	before, err := env.Queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: env.Workspace.ID, PeriodStart: period})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}

	if _, err := env.Pool.Exec(ctx, `update credit_ledger set created_at = now() - interval '2 hours' where step_id = $1`, stepID); err != nil {
		t.Fatalf("age reservation: %v", err)
	}

	released, err := ReleaseStaleReservations(ctx)
	if err != nil || released < 1 {
		t.Fatalf("released = %d, err = %v", released, err)
	}
	after, err := env.Queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: env.Workspace.ID, PeriodStart: period})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	if after.Reserved != before.Reserved-10 {
		t.Fatalf("pool reserved = %v, want %v (10 released)", after.Reserved, before.Reserved-10)
	}

	// the refund is final: a second pass releases nothing more for this step
	if again, err := ReleaseStaleReservations(ctx); err != nil || again != 0 {
		t.Fatalf("second pass released = %d, err = %v", again, err)
	}
}
