package agents

import (
	"context"

	"bizMate/services/credits"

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
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	RunID       uuid.UUID
	ActionID    uuid.UUID
	Target      credits.Target
}

func NewCreditMeter(workspaceID, userID, runID, actionID uuid.UUID, background bool) Meter {
	target := credits.TargetUser
	if background {
		target = credits.TargetBackground
	}
	return creditMeter{WorkspaceID: workspaceID, UserID: userID, RunID: runID, ActionID: actionID, Target: target}
}

func (m creditMeter) Reserve(ctx context.Context, estimate int) (Reservation, error) {
	stepID, err := credits.ReserveFor(ctx, m.WorkspaceID, m.UserID, m.RunID, m.ActionID, float64(estimate), m.Target)
	if err != nil {
		return nil, err
	}
	return creditReservation{stepID: stepID}, nil
}

type creditReservation struct {
	stepID uuid.UUID
}

// Settle and Release use a background context: accounting must complete even
// when the run was canceled.
func (r creditReservation) Settle(actual int) error {
	return credits.Settle(context.Background(), r.stepID, float64(actual))
}

func (r creditReservation) Release() error {
	return credits.Refund(context.Background(), r.stepID)
}
