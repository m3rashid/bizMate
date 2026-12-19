package httpx

import (
	"bizMate/internal/data/dbx"
	"encoding/binary"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// v2: the item encoding changed from Fiber's msgp format, so old counters are left to expire.
const rateLimitKeyPrefix = "ratelimit:v2:"

// RateLimitStore applies one atomic sliding-window step; each backend implements the same contract.
type RateLimitStore interface {
	Take(key string, max int, expiration, ts uint64) (remaining int, resetIn uint64, err error)
}

type memoryRateLimitStore struct {
	mu    sync.Mutex
	items map[string]memoryRateLimitEntry
}

type memoryRateLimitEntry struct {
	item      rateLimitItem
	expiresAt time.Time
}

func NewMemoryRateLimitStore() RateLimitStore {
	return &memoryRateLimitStore{items: map[string]memoryRateLimitEntry{}}
}

// Take is the atomic in-memory step; its mutex also sweeps expired keys, bounding the map against an attacker.
func (s *memoryRateLimitStore) Take(key string, max int, expiration, ts uint64) (int, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item := rateLimitItem{}
	if entry, ok := s.items[key]; ok {
		if entry.expiresAt.IsZero() || time.Now().Before(entry.expiresAt) {
			item = entry.item
		}
	}

	item, remaining, resetInSec := takeToken(item, max, expiration, ts)
	s.items[key] = memoryRateLimitEntry{
		item:      item,
		expiresAt: time.Now().Add(time.Duration(resetInSec+expiration) * time.Second),
	}

	if len(s.items) > 4096 {
		now := time.Now()
		for k, entry := range s.items {
			if !entry.expiresAt.IsZero() && now.After(entry.expiresAt) {
				delete(s.items, k)
			}
		}
	}
	return remaining, resetInSec, nil
}

type redisRateLimitStore struct {
	client *redis.Client
}

func NewRedisRateLimitStore(client *redis.Client) RateLimitStore {
	return &redisRateLimitStore{client: client}
}

// Take runs the read-modify-write under a Redis WATCH, retrying when another instance changed the key.
func (s *redisRateLimitStore) Take(key string, max int, expiration, ts uint64) (int, uint64, error) {
	ctx, cancel := dbx.RedisCtx()
	defer cancel()

	fullKey := rateLimitKeyPrefix + key
	for attempt := 0; attempt < 5; attempt++ {
		var remaining int
		var resetIn uint64
		err := s.client.Watch(ctx, func(tx *redis.Tx) error {
			raw, err := tx.Get(ctx, fullKey).Bytes()
			if err != nil && err != redis.Nil {
				return err
			}
			item := rateLimitItem{}
			if len(raw) > 0 {
				item, _ = unmarshalRateLimitItem(raw)
			}
			item, remaining, resetIn = takeToken(item, max, expiration, ts)
			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Set(ctx, fullKey, item.marshal(), time.Duration(resetIn+expiration)*time.Second)
				return nil
			})
			return err
		}, fullKey)
		if err == redis.TxFailedErr {
			continue
		}
		return remaining, resetIn, err
	}
	return 0, 0, redis.TxFailedErr
}

// rateLimitItem is the sliding window state: hits in the current and previous window, and the window end.
type rateLimitItem struct {
	currHits int
	prevHits int
	exp      uint64
}

// marshal is a fixed 24-byte big-endian triple; short or foreign values fail the decode and start a fresh window.
func (i rateLimitItem) marshal() []byte {
	b := make([]byte, 24)
	binary.BigEndian.PutUint64(b[0:], uint64(i.currHits))
	binary.BigEndian.PutUint64(b[8:], uint64(i.prevHits))
	binary.BigEndian.PutUint64(b[16:], i.exp)
	return b
}

func unmarshalRateLimitItem(b []byte) (rateLimitItem, bool) {
	if len(b) != 24 {
		return rateLimitItem{}, false
	}
	return rateLimitItem{
		currHits: int(binary.BigEndian.Uint64(b[0:])),
		prevHits: int(binary.BigEndian.Uint64(b[8:])),
		exp:      binary.BigEndian.Uint64(b[16:]),
	}, true
}

// takeToken applies one weighted sliding-window step to a stored item.
func takeToken(item rateLimitItem, max int, expiration, ts uint64) (rateLimitItem, int, uint64) {
	if item.exp == 0 {
		item.exp = ts + expiration
	} else if ts >= item.exp {
		elapsed := ts - item.exp
		if elapsed >= expiration {
			item.prevHits = 0
			item.currHits = 0
			item.exp = ts + expiration
		} else {
			item.prevHits = item.currHits
			item.currHits = 0
			item.exp = ts + expiration - elapsed
		}
	}
	item.currHits++

	resetInSec := item.exp - ts
	weight := float64(resetInSec) / float64(expiration)
	remaining := max - (int(float64(item.prevHits)*weight) + item.currHits)
	return item, remaining, resetInSec
}

// RateLimit is the net/http weighted sliding-window limiter: same headers, 429 and window semantics as before.
func RateLimit(max int, window time.Duration, keyFn func(*http.Request) string, store RateLimitStore) func(http.Handler) http.Handler {
	return rateLimit(max, window, keyFn, store, time.Now)
}

func rateLimit(max int, window time.Duration, keyFn func(*http.Request) string, store RateLimitStore, now func() time.Time) func(http.Handler) http.Handler {
	if store == nil {
		store = NewMemoryRateLimitStore()
	}
	expiration := uint64(math.Ceil(window.Seconds()))
	if expiration < 1 {
		expiration = 1
	}
	// when the shared store is unreachable, limits degrade to per-instance instead of failing open
	fallback := NewMemoryRateLimitStore()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			ts := uint64(now().Unix())

			remaining, resetInSec, err := store.Take(key, max, expiration, ts)
			if err != nil {
				remaining, resetInSec, _ = fallback.Take(key, max, expiration, ts)
			}

			if remaining < 0 {
				w.Header().Set("Retry-After", strconv.FormatUint(resetInSec, 10))
				SendStatus(w, http.StatusTooManyRequests)
				return
			}

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(max))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			w.Header().Set("X-RateLimit-Reset", strconv.FormatUint(resetInSec, 10))
			next.ServeHTTP(w, r)
		})
	}
}
