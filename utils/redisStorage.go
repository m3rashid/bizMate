package utils

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
)

const rateLimitKeyPrefix = "ratelimit:"

// redisStorage adapts the shared Redis client to fiber.Storage, so the rate
// limiter counts across API instances instead of once per process.
type redisStorage struct {
	client *redis.Client
}

func (s *redisStorage) Get(key string) ([]byte, error) {
	ctx, cancel := redisCtx()
	defer cancel()

	value, err := s.client.Get(ctx, rateLimitKeyPrefix+key).Bytes()
	if err == redis.Nil {
		return nil, nil
	}
	return value, err
}

func (s *redisStorage) Set(key string, value []byte, expiration time.Duration) error {
	ctx, cancel := redisCtx()
	defer cancel()

	return s.client.Set(ctx, rateLimitKeyPrefix+key, value, expiration).Err()
}

func (s *redisStorage) Delete(key string) error {
	ctx, cancel := redisCtx()
	defer cancel()

	return s.client.Del(ctx, rateLimitKeyPrefix+key).Err()
}

func (s *redisStorage) Reset() error {
	ctx, cancel := redisCtx()
	defer cancel()

	iter := s.client.Scan(ctx, 0, rateLimitKeyPrefix+"*", 100).Iterator()
	for iter.Next(ctx) {
		if err := s.client.Del(ctx, iter.Val()).Err(); err != nil {
			return err
		}
	}
	return iter.Err()
}

// Close is a no-op: the client is shared and owned by the process.
func (s *redisStorage) Close() error {
	return nil
}

var _ fiber.Storage = (*redisStorage)(nil)
