// Package retention deletes agent data once it is past its useful life. The
// credit ledger is never touched.
package retention

import (
	"context"
	"log"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/jackc/pgx/v5/pgtype"
)

type Config struct {
	PromptsAfter     time.Duration
	PayloadsAfter    time.Duration
	EventsAfter      time.Duration
	ApprovalsAfter   time.Duration
	TokensAfter      time.Duration
	CodesAfter       time.Duration
	RunsAfter        time.Duration
	ConnectionsAfter time.Duration
	AccountsAfter    time.Duration
	// DryRun runs every rule in a rolled-back transaction and reports what
	// would be deleted.
	DryRun bool
}

func DefaultConfig() Config {
	return Config{
		PromptsAfter:     90 * 24 * time.Hour,
		PayloadsAfter:    30 * 24 * time.Hour,
		EventsAfter:      30 * 24 * time.Hour,
		ApprovalsAfter:   365 * 24 * time.Hour,
		TokensAfter:      30 * 24 * time.Hour,
		CodesAfter:       24 * time.Hour,
		RunsAfter:        365 * 24 * time.Hour,
		ConnectionsAfter: 365 * 24 * time.Hour,
		AccountsAfter:    2 * 365 * 24 * time.Hour,
	}
}

type Stats struct {
	PromptsCleared      int64
	EventsDeleted       int64
	PayloadsCleared     int64
	ApprovalsDeleted    int64
	TokensDeleted       int64
	CodesDeleted        int64
	ConsentDeleted      int64
	RunsDeleted         int64
	ConnectionsDeleted  int64
	AccountsDeleted     int64
	RateBucketsDeleted  int64
	ElicitationsDeleted int64
}

func cutoff(now time.Time, after time.Duration) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: now.Add(-after), Valid: true}
}

// Run applies every retention rule once and returns what it removed. A
// dry-run applies them inside a rolled-back transaction.
func Run(ctx context.Context, queries *repository.Queries, config Config) (Stats, error) {
	if !config.DryRun {
		return apply(ctx, queries, config, time.Now())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return Stats{}, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return Stats{}, err
	}
	defer tx.Rollback(ctx)
	return apply(ctx, queries.WithTx(tx), config, time.Now())
}

func apply(ctx context.Context, queries *repository.Queries, config Config, now time.Time) (Stats, error) {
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
	// a code is kept for a day after it expires, not deleted at expiry
	if stats.CodesDeleted, err = queries.DeleteOldAuthorizationCodes(ctx, cutoff(now, config.CodesAfter)); err != nil {
		return stats, err
	}
	// consent grants are immutable decision records: a new consent supersedes
	// them and connection revocation is tracked on the connection, so they are
	// pruned a year after they were made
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

	stats.RateBucketsDeleted, _ = queries.DeleteStaleRateLimitBuckets(ctx, cutoff(now, 24*time.Hour))
	stats.ElicitationsDeleted, _ = queries.DeleteOldElicitationAnswers(ctx, cutoff(now, 24*time.Hour))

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
			log.Printf("retention: prompts=%d events=%d payloads=%d approvals=%d tokens=%d codes=%d consent=%d runs=%d connections=%d accounts=%d rateBuckets=%d elicitations=%d",
				stats.PromptsCleared, stats.EventsDeleted, stats.PayloadsCleared, stats.ApprovalsDeleted,
				stats.TokensDeleted, stats.CodesDeleted, stats.ConsentDeleted, stats.RunsDeleted,
				stats.ConnectionsDeleted, stats.AccountsDeleted, stats.RateBucketsDeleted, stats.ElicitationsDeleted)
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
