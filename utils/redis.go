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

// GetRedisClient returns the shared client, nil without REDIS_URL; throttles then stay per-process, correct for one instance.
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
