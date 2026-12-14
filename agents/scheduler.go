package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"bizMate/queue"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInvalidSchedule = errors.New("invalid schedule")

// ParseSchedule supports "every <n>m", "every <n>h" and "daily HH:MM" (UTC).
// shortcut: no cron expressions yet; the workflow scheduler owns richer
// schedules, upgrade here when agents need them.
func ParseSchedule(spec string, now time.Time) (time.Time, error) {
	normalized := strings.ToLower(strings.TrimSpace(spec))

	if strings.HasPrefix(normalized, "every ") {
		raw := strings.TrimSpace(strings.TrimPrefix(normalized, "every "))
		switch {
		case strings.HasSuffix(raw, "m"):
			minutes, err := strconv.Atoi(strings.TrimSuffix(raw, "m"))
			if err != nil || minutes < 1 {
				return time.Time{}, ErrInvalidSchedule
			}
			return now.Add(time.Duration(minutes) * time.Minute), nil
		case strings.HasSuffix(raw, "h"):
			hours, err := strconv.Atoi(strings.TrimSuffix(raw, "h"))
			if err != nil || hours < 1 {
				return time.Time{}, ErrInvalidSchedule
			}
			return now.Add(time.Duration(hours) * time.Hour), nil
		}
		return time.Time{}, ErrInvalidSchedule
	}

	if strings.HasPrefix(normalized, "daily ") {
		clock, err := time.Parse("15:04", strings.TrimSpace(strings.TrimPrefix(normalized, "daily ")))
		if err != nil {
			return time.Time{}, ErrInvalidSchedule
		}
		next := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, time.UTC)
		if !next.After(now) {
			next = next.Add(24 * time.Hour)
		}
		return next, nil
	}

	return time.Time{}, ErrInvalidSchedule
}

// StartScheduler checks due schedules every 30 seconds until ctx is canceled.
func StartScheduler(ctx context.Context, q queue.Queue) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runDueSchedules(ctx, q)
			}
		}
	}()
}

func runDueSchedules(ctx context.Context, q queue.Queue) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return
	}
	queries := repository.New(pgConn)
	now := time.Now().UTC()

	due, err := queries.ListDueAgentSchedules(ctx, repository.ListDueAgentSchedulesParams{
		NextRunAt: pgtype.Timestamptz{Time: now, Valid: true},
		Limit:     20,
	})
	if err != nil {
		return
	}

	for _, schedule := range due {
		next, parseErr := ParseSchedule(schedule.Schedule, now)
		if parseErr != nil {
			// a broken schedule parks itself for a day instead of hot-looping
			next = now.Add(24 * time.Hour)
		}

		agentRow, agentErr := queries.GetAgentById(ctx, schedule.AgentID)
		if agentErr == nil && agentRow.Status == "active" {
			runID, idErr := utils.GenerateUuidV7()
			if idErr == nil {
				run, runErr := queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
					ID:          runID,
					AgentID:     schedule.AgentID,
					WorkspaceID: schedule.WorkspaceID,
					OwnerID:     agentRow.OwnerID,
					Trigger:     "schedule",
					Prompt:      schedule.Prompt,
				})
				if runErr == nil {
					dispatchScheduledRun(ctx, q, queries, run.ID)
				}
			}
		}

		_, _ = queries.MarkAgentScheduleRun(ctx, repository.MarkAgentScheduleRunParams{
			ID:        schedule.ID,
			LastRunAt: pgtype.Timestamptz{Time: now, Valid: true},
			NextRunAt: pgtype.Timestamptz{Time: next, Valid: true},
		})
	}
}

func dispatchScheduledRun(ctx context.Context, q queue.Queue, queries *repository.Queries, runID uuid.UUID) {
	if q == nil {
		go ExecuteRun(context.Background(), queries, runID)
		return
	}
	body, err := json.Marshal(Job{Kind: JobKindRun, RunID: runID})
	if err != nil {
		return
	}
	_ = q.Send(ctx, body)
}
