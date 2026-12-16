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

// Cooldown claims a key once per ttl window, shared across instances with Redis and bounded in memory otherwise.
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
		// a Redis outage degrades to per-instance limits, it does not take the endpoint down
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

	// hard cap: evict one entry instead of scanning; the evicted key only loses its cooldown, worst case one extra send.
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

// redisClaim atomically claims key for ttl; split out so tests can hit a real Redis without the process-wide client.
func redisClaim(client *redis.Client, key string, ttl time.Duration) (bool, error) {
	ctx, cancel := redisCtx()
	defer cancel()
	return client.SetNX(ctx, key, time.Now().UnixMilli(), ttl).Result()
}
