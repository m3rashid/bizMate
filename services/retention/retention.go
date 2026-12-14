// Package retention deletes agent data once it is past its useful life. The
// credit ledger is never touched.
package retention

import (
	"context"
	"log"
	"time"

	"bizMate/repository"

	"github.com/jackc/pgx/v5/pgtype"
)

type Config struct {
	PromptsAfter     time.Duration
	PayloadsAfter    time.Duration
	EventsAfter      time.Duration
	ApprovalsAfter   time.Duration
	TokensAfter      time.Duration
	RunsAfter        time.Duration
	ConnectionsAfter time.Duration
	AccountsAfter    time.Duration
}

func DefaultConfig() Config {
	return Config{
		PromptsAfter:     90 * 24 * time.Hour,
		PayloadsAfter:    30 * 24 * time.Hour,
		EventsAfter:      30 * 24 * time.Hour,
		ApprovalsAfter:   365 * 24 * time.Hour,
		TokensAfter:      30 * 24 * time.Hour,
		RunsAfter:        365 * 24 * time.Hour,
		ConnectionsAfter: 365 * 24 * time.Hour,
		AccountsAfter:    2 * 365 * 24 * time.Hour,
	}
}

type Stats struct {
	PromptsCleared     int64
	EventsDeleted      int64
	PayloadsCleared    int64
	ApprovalsDeleted   int64
	TokensDeleted      int64
	CodesDeleted       int64
	ConsentDeleted     int64
	RunsDeleted        int64
	ConnectionsDeleted int64
	AccountsDeleted    int64
}

func cutoff(now time.Time, after time.Duration) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: now.Add(-after), Valid: true}
}

// Run applies every retention rule once and returns what it removed.
func Run(ctx context.Context, queries *repository.Queries, config Config) (Stats, error) {
	now := time.Now()
	stats := Stats{}
	var err error

	if stats.PromptsCleared, err = queries.ClearOldAgentRunPrompts(ctx, cutoff(now, config.PromptsAfter)); err != nil {
		return stats, err
	}
	if stats.EventsDeleted, err = queries.DeleteOldAgentRunEvents(ctx, cutoff(now, config.EventsAfter)); err != nil {
		return stats, err
	}
	if stats.PayloadsCleared, err = queries.ClearOldAgentActionPayloads(ctx, cutoff(now, config.PayloadsAfter)); err != nil {
		return stats, err
	}
	if stats.ApprovalsDeleted, err = queries.DeleteOldApprovals(ctx, cutoff(now, config.ApprovalsAfter)); err != nil {
		return stats, err
	}
	if stats.TokensDeleted, err = queries.DeleteOldOAuthTokens(ctx, cutoff(now, config.TokensAfter)); err != nil {
		return stats, err
	}
	if stats.CodesDeleted, err = queries.DeleteOldAuthorizationCodes(ctx, pgtype.Timestamptz{Time: now, Valid: true}); err != nil {
		return stats, err
	}
	if stats.ConsentDeleted, err = queries.DeleteOldConsentGrants(ctx, cutoff(now, config.ApprovalsAfter)); err != nil {
		return stats, err
	}
	if stats.RunsDeleted, err = queries.DeleteOldAgentRuns(ctx, cutoff(now, config.RunsAfter)); err != nil {
		return stats, err
	}
	if stats.ConnectionsDeleted, err = queries.DeleteOldAgentConnections(ctx, cutoff(now, config.ConnectionsAfter)); err != nil {
		return stats, err
	}
	if stats.AccountsDeleted, err = queries.DeleteOldCreditAccounts(ctx, pgtype.Date{Time: now.Add(-config.AccountsAfter), Valid: true}); err != nil {
		return stats, err
	}

	_ = queries.DeleteStaleRateLimitBuckets(ctx, pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true})
	_ = queries.DeleteOldElicitationAnswers(ctx, pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true})

	return stats, nil
}

// StartWorker runs retention at startup and then every six hours.
func StartWorker(ctx context.Context, queries *repository.Queries, config Config) {
	go func() {
		run := func() {
			stats, err := Run(ctx, queries, config)
			if err != nil {
				log.Println("retention: failed:", err)
				return
			}
			log.Printf("retention: prompts=%d events=%d payloads=%d approvals=%d tokens=%d codes=%d consent=%d runs=%d",
				stats.PromptsCleared, stats.EventsDeleted, stats.PayloadsCleared, stats.ApprovalsDeleted,
				stats.TokensDeleted, stats.CodesDeleted, stats.ConsentDeleted, stats.RunsDeleted)
		}

		run()
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}
