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

// retentionBatch bounds one DELETE: bigger batches mean fewer round trips,
// smaller ones keep each statement far from the pool's statement timeout.
const retentionBatch = 500

// drain runs one batched rule until a batch comes back short.
func drain(step func() (int64, error)) (int64, error) {
	var total int64
	for {
		rows, err := step()
		if err != nil {
			return total, err
		}
		total += rows
		if rows < retentionBatch {
			return total, nil
		}
	}
}

func apply(ctx context.Context, queries *repository.Queries, config Config, now time.Time) (Stats, error) {
	stats := Stats{}

	// one failing rule (a timeout, a lock) must not stop the rest: log it and
	// move on, the next pass retries it
	rule := func(name string, step func() (int64, error)) int64 {
		total, err := drain(step)
		if err != nil {
			log.Printf("retention: %s failed after %d rows: %v", name, total, err)
		}
		return total
	}

	stats.PromptsCleared = rule("run prompts", func() (int64, error) {
		return queries.ClearOldAgentRunPrompts(ctx, repository.ClearOldAgentRunPromptsParams{UpdatedAt: cutoff(now, config.PromptsAfter), Limit: retentionBatch})
	})
	stats.EventsDeleted = rule("run events", func() (int64, error) {
		return queries.DeleteOldAgentRunEvents(ctx, repository.DeleteOldAgentRunEventsParams{CreatedAt: cutoff(now, config.EventsAfter), Limit: retentionBatch})
	})
	stats.PayloadsCleared = rule("action payloads", func() (int64, error) {
		return queries.ClearOldAgentActionPayloads(ctx, repository.ClearOldAgentActionPayloadsParams{CreatedAt: cutoff(now, config.PayloadsAfter), Limit: retentionBatch})
	})
	stats.ApprovalsDeleted = rule("approvals", func() (int64, error) {
		return queries.DeleteOldApprovals(ctx, repository.DeleteOldApprovalsParams{CreatedAt: cutoff(now, config.ApprovalsAfter), Limit: retentionBatch})
	})
	stats.TokensDeleted = rule("oauth tokens", func() (int64, error) {
		return queries.DeleteOldOAuthTokens(ctx, repository.DeleteOldOAuthTokensParams{ExpiresAt: cutoff(now, config.TokensAfter), Limit: retentionBatch})
	})
	// a code is kept for a day after it expires, not deleted at expiry
	stats.CodesDeleted = rule("authorization codes", func() (int64, error) {
		return queries.DeleteOldAuthorizationCodes(ctx, repository.DeleteOldAuthorizationCodesParams{ExpiresAt: cutoff(now, config.CodesAfter), Limit: retentionBatch})
	})
	// consent grants are immutable decision records: a new consent supersedes
	// them and connection revocation is tracked on the connection, so they are
	// pruned a year after they were made
	stats.ConsentDeleted = rule("consent grants", func() (int64, error) {
		return queries.DeleteOldConsentGrants(ctx, repository.DeleteOldConsentGrantsParams{CreatedAt: cutoff(now, config.ApprovalsAfter), Limit: retentionBatch})
	})
	stats.RunsDeleted = rule("agent runs", func() (int64, error) {
		return queries.DeleteOldAgentRuns(ctx, repository.DeleteOldAgentRunsParams{CreatedAt: cutoff(now, config.RunsAfter), Limit: retentionBatch})
	})
	stats.ConnectionsDeleted = rule("agent connections", func() (int64, error) {
		return queries.DeleteOldAgentConnections(ctx, repository.DeleteOldAgentConnectionsParams{RevokedAt: cutoff(now, config.ConnectionsAfter), Limit: retentionBatch})
	})
	stats.AccountsDeleted = rule("credit accounts", func() (int64, error) {
		return queries.DeleteOldCreditAccounts(ctx, repository.DeleteOldCreditAccountsParams{PeriodStart: pgtype.Date{Time: now.Add(-config.AccountsAfter), Valid: true}, Limit: retentionBatch})
	})
	stats.RateBucketsDeleted = rule("rate buckets", func() (int64, error) {
		return queries.DeleteStaleRateLimitBuckets(ctx, repository.DeleteStaleRateLimitBucketsParams{UpdatedAt: cutoff(now, 24*time.Hour), Limit: retentionBatch})
	})
	stats.ElicitationsDeleted = rule("elicitation answers", func() (int64, error) {
		return queries.DeleteOldElicitationAnswers(ctx, repository.DeleteOldElicitationAnswersParams{CreatedAt: cutoff(now, 24*time.Hour), Limit: retentionBatch})
	})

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
