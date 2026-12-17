package agents

import (
	"context"
	"fmt"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/services/credits"
	"bizMate/internal/services/notifications"

	"github.com/jackc/pgx/v5/pgtype"
)

// budgetWatcher emits at most one warning per threshold (80%, 100%) across the allowance,
// workspace pool and background buckets of one run.
type budgetWatcher struct {
	queries    *repository.Queries
	store      RunStore
	run        repository.AgentRun
	persistCtx context.Context
	warned     int
}

type budgetCandidate struct {
	label   string
	account repository.CreditAccount
}

// closestBudgetLimit returns the highest exhaustion threshold (0, 80 or 100) among the real limits.
func closestBudgetLimit(candidates []budgetCandidate) (int, budgetCandidate) {
	threshold := 0
	var hit budgetCandidate
	for _, candidate := range candidates {
		if candidate.account.Limit <= 0 {
			continue
		}
		used := candidate.account.Used + candidate.account.Reserved
		level := 0
		switch {
		case used >= candidate.account.Limit:
			level = 100
		case used*5 >= candidate.account.Limit*4: // 80%, integer arithmetic
			level = 80
		}
		if level > threshold {
			threshold, hit = level, candidate
		}
	}
	return threshold, hit
}

func (b *budgetWatcher) warn(ctx context.Context) {
	if b.warned >= 100 {
		return
	}
	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

	// the allowance, workspace pool and background bucket are all real limits; warn on the one closest to exhaustion
	candidates := []budgetCandidate{}
	// a scheduled run never touches the owner's allowance, so it is not their limit to warn about
	if b.run.Trigger != "schedule" {
		if account, err := b.queries.GetAllowanceAccount(ctx, repository.GetAllowanceAccountParams{
			WorkspaceID: b.run.WorkspaceID,
			UserID:      pgtype.UUID{Bytes: b.run.OwnerID, Valid: true},
			PeriodStart: period,
		}); err == nil {
			candidates = append(candidates, budgetCandidate{"allowance", account})
		}
	}
	if account, err := b.queries.GetPoolAccount(ctx, repository.GetPoolAccountParams{WorkspaceID: b.run.WorkspaceID, PeriodStart: period}); err == nil {
		candidates = append(candidates, budgetCandidate{"workspace pool", account})
	}
	if account, err := b.queries.GetBackgroundAccount(ctx, repository.GetBackgroundAccountParams{WorkspaceID: b.run.WorkspaceID, PeriodStart: period}); err == nil {
		candidates = append(candidates, budgetCandidate{"background budget", account})
	}

	threshold, hit := closestBudgetLimit(candidates)
	if threshold <= b.warned {
		return
	}
	b.warned = threshold

	event := "budget.warning"
	title := "Agent budget running low"
	body := fmt.Sprintf("Your agent has used 80%% of the %s.", hit.label)
	if threshold == 100 {
		event = "budget.exhausted"
		title = "Agent budget exhausted"
		body = fmt.Sprintf("Your agent has used the whole %s.", hit.label)
	}
	go jobs.LogInfo(repository.AgentEventBudgetThreshold, "", b.run.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": b.run.AgentID.String(), "owner_id": b.run.OwnerID.String(), "threshold": fmt.Sprint(threshold),
	})
	_, _ = b.store.AppendEvent(b.persistCtx, b.run.ID, event, map[string]interface{}{
		"used": hit.account.Used, "reserved": hit.account.Reserved, "limit": hit.account.Limit, "account": hit.label,
	})
	notifications.NotifyAgentUser(ctx, b.queries, b.run.WorkspaceID, b.run.OwnerID, title, body,
		"/app/"+b.run.WorkspaceID.String()+"/usage", b.run.AgentID)
}
