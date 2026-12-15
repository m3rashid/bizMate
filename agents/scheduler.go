package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInvalidSchedule = errors.New("invalid schedule")

// ParseSchedule supports "every <n>m", "every <n>h" and "daily HH:MM" in the
// location of now. shortcut: no cron expressions yet; the workflow scheduler
// owns richer schedules, upgrade here when agents need them.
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
		next := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
		if !next.After(now) {
			// re-derive from the date instead of adding 24h: across a DST
			// change the wall clock must stay at HH:MM
			year, month, day := now.AddDate(0, 0, 1).Date()
			next = time.Date(year, month, day, clock.Hour(), clock.Minute(), 0, 0, now.Location())
		}
		return next, nil
	}

	return time.Time{}, ErrInvalidSchedule
}

const approvalTTL = 7 * 24 * time.Hour

// expireStaleApprovals fails actions and runs whose approval was never decided.
func expireStaleApprovals(ctx context.Context, queries *repository.Queries) {
	expired, err := queries.ExpireStaleApprovals(ctx, pgtype.Timestamptz{Time: time.Now().Add(-approvalTTL), Valid: true})
	if err != nil {
		return
	}
	code := "approval_expired"
	for _, approval := range expired {
		_, _ = queries.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
			ID:         approval.ActionID,
			Status:     "failed",
			ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Status_2:   "pending_approval",
		})
		action, err := queries.GetAgentAction(ctx, approval.ActionID)
		if err != nil {
			continue
		}
		_, _ = queries.UpdateAgentRunStatus(ctx, repository.UpdateAgentRunStatusParams{
			ID:        action.RunID,
			Status:    "failed",
			ErrorCode: &code,
			Status_2:  "waiting_approval",
		})
		if run, err := queries.GetAgentRun(ctx, action.RunID); err == nil {
			agentName := "Your agent"
			if agentRow, err := queries.GetAgentById(ctx, run.AgentID); err == nil {
				agentName = agentRow.Name
			}
			notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, "Approval expired",
				agentName+"'s action waited 7 days without a decision and was canceled.",
				"/app/"+run.WorkspaceID.String()+"/approvals", approval.ID)
		}
	}
}

// StartScheduler checks due schedules every 30 seconds until ctx is canceled.
func StartScheduler(ctx context.Context, q utils.Queue) {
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

func runDueSchedules(ctx context.Context, q utils.Queue) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return
	}
	queries := repository.New(pgConn)
	expireStaleApprovals(ctx, queries)
	now := time.Now().UTC()

	due, err := queries.ListDueAgentSchedules(ctx, repository.ListDueAgentSchedulesParams{
		NextRunAt: pgtype.Timestamptz{Time: now, Valid: true},
		Limit:     20,
	})
	if err != nil {
		return
	}

	for _, schedule := range due {
		policy, policyErr := queries.GetWorkspaceAgentPolicy(ctx, schedule.WorkspaceID)
		if policyErr != nil || !policy.BackgroundEnabled {
			continue
		}

		location := time.UTC
		if schedule.Timezone != "" {
			if loc, err := time.LoadLocation(schedule.Timezone); err == nil {
				location = loc
			}
		}
		next, parseErr := ParseSchedule(schedule.Schedule, now.In(location))
		if parseErr != nil {
			// a broken schedule parks itself for a day instead of hot-looping
			next = now.Add(24 * time.Hour)
		}

		// a paused agent must not consume its slot: leave the schedule due so
		// it fires once when the agent is resumed
		agentRow, agentErr := queries.GetAgentById(ctx, schedule.AgentID)
		if agentErr != nil || agentRow.Status != "active" {
			continue
		}

		// claim first: two workers must not dispatch the same schedule twice
		if _, err := queries.ClaimAgentScheduleRun(ctx, repository.ClaimAgentScheduleRunParams{
			ID:          schedule.ID,
			LastRunAt:   pgtype.Timestamptz{Time: now, Valid: true},
			NextRunAt:   pgtype.Timestamptz{Time: next, Valid: true},
			NextRunAt_2: schedule.NextRunAt,
		}); err != nil {
			continue
		}

		runID, idErr := utils.GenerateUuidV7()
		if idErr != nil {
			continue
		}
		run, runErr := queries.CreateAgentRun(ctx, repository.CreateAgentRunParams{
			ID:          runID,
			AgentID:     schedule.AgentID,
			WorkspaceID: schedule.WorkspaceID,
			OwnerID:     agentRow.OwnerID,
			Trigger:     "schedule",
			Prompt:      schedule.Prompt,
		})
		if runErr != nil {
			continue
		}
		go utils.LogInfo(repository.AgentEventRunProposed, "", schedule.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": schedule.AgentID.String(), "owner_id": agentRow.OwnerID.String(), "run_id": run.ID.String(),
		})
		dispatchScheduledRun(ctx, q, queries, run.ID)
	}
}

func dispatchScheduledRun(ctx context.Context, q utils.Queue, queries *repository.Queries, runID uuid.UUID) {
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
