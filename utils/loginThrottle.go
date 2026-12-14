package utils

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// shortcut: without REDIS_URL the lock is per-instance and resets on restart;
// with Redis it is shared, so N instances do not multiply the attempt budget.

const (
	loginMaxFailedAttempts = 5
	loginLockDuration      = 15 * time.Minute
	loginAttemptMapLimit   = 10_000
)

type loginAttempt struct {
	failures int
	lockedTo time.Time
}

var loginAttempts = struct {
	sync.Mutex
	m map[string]*loginAttempt
}{m: map[string]*loginAttempt{}}

func loginRedisKeys(email string) (failKey string, lockKey string) {
	key := strings.ToLower(email)
	return "login:fail:" + key, "login:lock:" + key
}

// IsLoginLocked reports whether this email is temporarily locked after repeated
// failures. Locking every email (existing or not) is deliberate: it prevents
// account enumeration through the throttle response.
func IsLoginLocked(email string) bool {
	if client := GetRedisClient(); client != nil {
		_, lockKey := loginRedisKeys(email)
		ctx, cancel := redisCtx()
		defer cancel()
		n, err := client.Exists(ctx, lockKey).Result()
		if err == nil {
			return n > 0
		}
		log.Println("login throttle: redis unavailable, falling back to memory:", err)
	}

	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	a, ok := loginAttempts.m[strings.ToLower(email)]
	return ok && time.Now().Before(a.lockedTo)
}

func RecordLoginFailure(email string) {
	if client := GetRedisClient(); client != nil {
		if recordLoginFailureRedis(client, email) {
			return
		}
		log.Println("login throttle: redis unavailable, falling back to memory")
	}

	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	// opportunistic sweep so attacker-spammed keys cannot grow the map unbounded
	if len(loginAttempts.m) >= loginAttemptMapLimit {
		now := time.Now()
		for k, a := range loginAttempts.m {
			if now.After(a.lockedTo) {
				delete(loginAttempts.m, k)
			}
		}
	}

	key := strings.ToLower(email)
	a := loginAttempts.m[key]
	if a == nil {
		a = &loginAttempt{}
		loginAttempts.m[key] = a
	}
	a.failures++
	if a.failures >= loginMaxFailedAttempts {
		a.lockedTo = time.Now().Add(loginLockDuration)
		a.failures = 0
	}
}

// recordLoginFailureRedis counts the failure and sets the lock atomically
// enough: the lock wins even if two instances cross the threshold together.
func recordLoginFailureRedis(client *redis.Client, email string) bool {
	failKey, lockKey := loginRedisKeys(email)
	ctx, cancel := redisCtx()
	defer cancel()

	failures, err := client.Incr(ctx, failKey).Result()
	if err != nil {
		return false
	}
	if err := client.PExpire(ctx, failKey, loginLockDuration).Err(); err != nil {
		return false
	}
	if failures >= int64(loginMaxFailedAttempts) {
		if err := client.Set(ctx, lockKey, time.Now().UnixMilli(), loginLockDuration).Err(); err != nil {
			return false
		}
		_ = client.Del(ctx, failKey).Err()
	}
	return true
}

func RecordLoginSuccess(email string) {
	if client := GetRedisClient(); client != nil {
		failKey, lockKey := loginRedisKeys(email)
		ctx, cancel := redisCtx()
		_ = client.Del(ctx, failKey, lockKey).Err()
		cancel()
	}

	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	delete(loginAttempts.m, strings.ToLower(email))
}
