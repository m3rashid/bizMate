// Package ratelimit is the shared per-user token bucket used by agent steps and
// MCP calls.
package ratelimit

import (
	"context"

	"bizMate/repository"

	"github.com/google/uuid"
)

const (
	DefaultPerMinute = 60
	DefaultBurst     = 120
)

type Limiter struct {
	Queries   *repository.Queries
	PerMinute float64
	Burst     float64
}

// Allow consumes one token for the user. Every connection and agent of that
// user in the workspace shares the same bucket.
func (l Limiter) Allow(ctx context.Context, userID, workspaceID uuid.UUID) (bool, error) {
	perMinute := l.PerMinute
	if perMinute <= 0 {
		perMinute = DefaultPerMinute
	}
	burst := l.Burst
	if burst <= 0 {
		burst = DefaultBurst
	}

	tokens, err := l.Queries.TakeRateLimitToken(ctx, repository.TakeRateLimitTokenParams{
		UserID:      userID,
		WorkspaceID: workspaceID,
		Burst:       burst,
		Refill:      perMinute / 60,
	})
	if err != nil {
		return false, err
	}
	return tokens >= 0, nil
}
