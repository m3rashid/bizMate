package utils

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisOpTimeout = 2 * time.Second

func redisCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), redisOpTimeout)
}

// Cooldown claims a key once per ttl window. It is shared across API instances
// when Redis is configured and falls back to a bounded in-memory map otherwise.
type Cooldown struct {
	mu    sync.Mutex
	items map[string]time.Time
	limit int
}

func NewCooldown(limit int) *Cooldown {
	return &Cooldown{items: map[string]time.Time{}, limit: limit}
}

// Allow claims key for ttl and reports whether it was free.
func (c *Cooldown) Allow(key string, ttl time.Duration) bool {
	if client := GetRedisClient(); client != nil {
		claimed, err := redisClaim(client, key, ttl)
		if err == nil {
			return claimed
		}
		// a Redis outage degrades to per-instance limits, it does not take the
		// endpoint down
		log.Println("throttle: redis unavailable, falling back to memory:", err)
	}
	return c.allowInMemory(key, ttl)
}

func (c *Cooldown) allowInMemory(key string, ttl time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	if at, ok := c.items[key]; ok {
		if now.Before(at.Add(ttl)) {
			return false
		}
		delete(c.items, key)
	}

	// hard cap: evict one entry instead of scanning the whole map. The
	// evicted key only loses its cooldown, so the worst case is one extra send.
	for len(c.items) >= c.limit {
		for k := range c.items {
			delete(c.items, k)
			break
		}
	}

	c.items[key] = now
	return true
}

// Len exposes the memory map size for tests.
func (c *Cooldown) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

// redisClaim atomically claims key for ttl. Split out so tests can exercise it
// against a real Redis without touching the process-wide client.
func redisClaim(client *redis.Client, key string, ttl time.Duration) (bool, error) {
	ctx, cancel := redisCtx()
	defer cancel()
	return client.SetNX(ctx, key, time.Now().UnixMilli(), ttl).Result()
}
