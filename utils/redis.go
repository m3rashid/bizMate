package utils

import (
	"log"
	"sync"

	"github.com/redis/go-redis/v9"
)

var (
	redisClient *redis.Client
	redisMu     sync.Mutex
)

// GetRedisClient returns the shared Redis client, or nil when REDIS_URL is not
// configured. Without Redis the short-lived state (throttles, rate limiting)
// stays per-process, which is correct for a single API instance only.
func GetRedisClient() *redis.Client {
	redisMu.Lock()
	defer redisMu.Unlock()

	if redisClient != nil {
		return redisClient
	}
	if Env.RedisUrl == "" {
		return nil
	}

	opts, err := redis.ParseURL(Env.RedisUrl)
	if err != nil {
		log.Println("redis: invalid REDIS_URL, falling back to in-memory state:", err)
		return nil
	}
	redisClient = redis.NewClient(opts)
	return redisClient
}
