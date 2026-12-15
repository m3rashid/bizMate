package utils

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Runs only when a throwaway Redis is available:
// TEST_REDIS_URL=redis://localhost:6379 go test ./utils -run TestRedis
func TestRedisClaimAndRateLimitStorage(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL not set")
	}

	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(opts)
	defer client.Close()

	key := "bizmate-test:" + time.Now().Format(time.RFC3339Nano)

	ok, err := redisClaim(client, key, time.Minute)
	if err != nil || !ok {
		t.Fatalf("first claim must win: ok=%v err=%v", ok, err)
	}
	ok, err = redisClaim(client, key, time.Minute)
	if err != nil || ok {
		t.Fatalf("second claim must lose: ok=%v err=%v", ok, err)
	}
	_ = client.Del(context.Background(), key).Err()
}
