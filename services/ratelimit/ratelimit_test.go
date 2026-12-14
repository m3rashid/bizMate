package ratelimit

import (
	"context"
	"os"
	"sync"
	"testing"

	"bizMate/infra/test/harness"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

// TestLimiterAllowsOnlyTheBurst hammers one user's bucket concurrently: the
// token bucket must hand out exactly the burst and no more.
func TestLimiterAllowsOnlyTheBurst(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()

	limiter := Limiter{Queries: env.Queries, PerMinute: 0.0001, Burst: 5}

	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := limiter.Allow(ctx, env.User.ID, env.Workspace.ID)
			if err != nil {
				t.Errorf("Allow() error = %v", err)
				return
			}
			if ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowed != 5 {
		t.Fatalf("allowed = %d, want exactly the burst (5)", allowed)
	}
}
