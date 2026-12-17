package dbx

import (
	"bizMate/internal/platform/env"
	"context"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisOpTimeout = 2 * time.Second

// RedisCtx bounds one Redis operation so an unreachable server cannot hold a request.
func RedisCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), redisOpTimeout)
}

var (
	redisClient *redis.Client
	redisMu     sync.Mutex
)

// GetRedisClient returns the shared client, nil without REDIS_URL; throttles then stay per-process, correct for one instance.
func GetRedisClient() *redis.Client {
	redisMu.Lock()
	defer redisMu.Unlock()

	if redisClient != nil {
		return redisClient
	}
	if env.Env.RedisUrl == "" {
		return nil
	}

	opts, err := redis.ParseURL(env.Env.RedisUrl)
	if err != nil {
		log.Println("redis: invalid REDIS_URL, falling back to in-memory state:", err)
		return nil
	}
	redisClient = redis.NewClient(opts)
	return redisClient
}
