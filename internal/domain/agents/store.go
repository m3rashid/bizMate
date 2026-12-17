package agents

import (
	"context"
	"encoding/json"
	"errors"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// RunStore persists run state and events; conditional updates mean a stale worker can never overwrite newer state.
type RunStore struct {
	Queries *repository.Queries
}

// Claim moves a queued run to running. ok is false when another worker won.
func (s RunStore) Claim(ctx context.Context, runID uuid.UUID) (repository.AgentRun, bool, error) {
	run, err := s.Queries.ClaimAgentRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.AgentRun{}, false, nil
	}
	if err != nil {
		return repository.AgentRun{}, false, err
	}
	return run, true, nil
}

// Transition updates the run only if it is still in the expected state.
func (s RunStore) Transition(ctx context.Context, runID uuid.UUID, from, to string, errorCode *string) (bool, error) {
	_, err := s.Queries.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
		ID:        runID,
		Status:    to,
		ErrorCode: errorCode,
		Status_2:  from,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// AppendEvent stores one event and wakes SSE listeners; a failed NOTIFY is not fatal since SSE falls back to polling.
func (s RunStore) AppendEvent(ctx context.Context, runID uuid.UUID, eventType string, payload interface{}) (repository.AgentRunEvent, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return repository.AgentRunEvent{}, err
	}

	// seq is max+1 without a lock, so writers can collide; the unique constraint rejects one and it retries.
	var event repository.AgentRunEvent
	for attempt := 0; attempt < 5; attempt++ {
		event, err = s.Queries.AppendAgentRunEvent(ctx, repository.AppendAgentRunEventParams{
			RunID:   runID,
			Type:    eventType,
			Payload: raw,
		})
		if err == nil {
			break
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			break
		}
	}
	if err != nil {
		return repository.AgentRunEvent{}, err
	}

	_ = s.Queries.NotifyAgentRun(ctx, runID.String())
	return event, nil
}

func (s RunStore) EventsAfter(ctx context.Context, runID uuid.UUID, seq int32) ([]repository.AgentRunEvent, error) {
	return s.Queries.ListAgentRunEventsAfter(ctx, repository.ListAgentRunEventsAfterParams{
		RunID: runID,
		Seq:   seq,
	})
}
