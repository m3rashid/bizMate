package agents

import (
	"context"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/credits"

	"github.com/google/uuid"
)

// Reservation is one metered model call.
type Reservation interface {
	Settle(actual int) error
	Release() error
}

// Meter reserves budget before a model call and closes the reservation after.
type Meter interface {
	Reserve(ctx context.Context, estimate int) (Reservation, error)
}

type creditMeter struct {
	Queries     *repository.Queries
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	RunID       uuid.UUID
	ActionID    uuid.UUID
	Target      credits.Target
}

func NewCreditMeter(queries *repository.Queries, workspaceID, userID, runID, actionID uuid.UUID, background bool) Meter {
	target := credits.TargetUser
	if background {
		target = credits.TargetBackground
	}
	return creditMeter{Queries: queries, WorkspaceID: workspaceID, UserID: userID, RunID: runID, ActionID: actionID, Target: target}
}

func (m creditMeter) Reserve(ctx context.Context, estimate int) (Reservation, error) {
	stepID, err := credits.ReserveFor(ctx, m.Queries, m.WorkspaceID, m.UserID, m.RunID, m.ActionID, int64(estimate), m.Target)
	if err != nil {
		return nil, err
	}
	return creditReservation{queries: m.Queries, stepID: stepID}, nil
}

type creditReservation struct {
	queries *repository.Queries
	stepID  uuid.UUID
}

// Settle and Release use a background context: accounting must complete even if the run was canceled.
func (r creditReservation) Settle(actual int) error {
	return credits.Settle(context.Background(), r.queries, r.stepID, int64(actual))
}

func (r creditReservation) Release() error {
	return credits.Refund(context.Background(), r.queries, r.stepID)
}
