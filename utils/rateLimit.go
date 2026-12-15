package utils

import (
	"encoding/binary"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const rateLimitKeyPrefix = "ratelimit:"

// RateLimitStore mirrors the fiber.Storage methods the sliding-window limiter
// uses, so the same keyspace can back either middleware.
type RateLimitStore interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte, expiration time.Duration) error
}

type memoryRateLimitStore struct {
	mu    sync.Mutex
	items map[string]memoryRateLimitEntry
}

type memoryRateLimitEntry struct {
	value     []byte
	expiresAt time.Time
}

func NewMemoryRateLimitStore() RateLimitStore {
	return &memoryRateLimitStore{items: map[string]memoryRateLimitEntry{}}
}

func (s *memoryRateLimitStore) Get(key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.items[key]
	if !ok {
		return nil, nil
	}
	if !entry.expiresAt.IsZero() && time.Now().After(entry.expiresAt) {
		delete(s.items, key)
		return nil, nil
	}
	return entry.value, nil
}

func (s *memoryRateLimitStore) Set(key string, value []byte, expiration time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry := memoryRateLimitEntry{value: value}
	if expiration > 0 {
		entry.expiresAt = time.Now().Add(expiration)
	}
	s.items[key] = entry
	return nil
}

type redisRateLimitStore struct {
	client *redis.Client
}

func NewRedisRateLimitStore(client *redis.Client) RateLimitStore {
	return &redisRateLimitStore{client: client}
}

func (s *redisRateLimitStore) Get(key string) ([]byte, error) {
	ctx, cancel := redisCtx()
	defer cancel()

	value, err := s.client.Get(ctx, rateLimitKeyPrefix+key).Bytes()
	if err == redis.Nil {
		return nil, nil
	}
	return value, err
}

func (s *redisRateLimitStore) Set(key string, value []byte, expiration time.Duration) error {
	ctx, cancel := redisCtx()
	defer cancel()

	return s.client.Set(ctx, rateLimitKeyPrefix+key, value, expiration).Err()
}

// rateLimitTaker is implemented by stores that can read-modify-write a counter
// atomically. Without it the middleware only serializes within one process, so
// N instances would each allow the full budget.
type rateLimitTaker interface {
	Take(key string, max int, expiration, ts uint64) (remaining int, resetIn uint64, err error)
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

// Take is the atomic in-memory step; its mutex also sweeps expired keys so an
// attacker cannot grow the map without bound.
func (s *memoryRateLimitStore) Take(key string, max int, expiration, ts uint64) (int, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item := rateLimitItem{}
	if entry, ok := s.items[key]; ok {
		if entry.expiresAt.IsZero() || time.Now().Before(entry.expiresAt) {
			item, _ = unmarshalRateLimitItem(entry.value)
		}
	}

	item, remaining, resetInSec := takeToken(item, max, expiration, ts)
	s.items[key] = memoryRateLimitEntry{
		value:     item.marshal(),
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

// Take runs the read-modify-write under a Redis WATCH, retrying when another
// instance changed the key first.
func (s *redisRateLimitStore) Take(key string, max int, expiration, ts uint64) (int, uint64, error) {
	ctx, cancel := redisCtx()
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

// rateLimitItem is the fiber limiter's stored entry. The msgp wire format is
// kept compatible so counters already in Redis keep counting after the swap.
type rateLimitItem struct {
	currHits int
	prevHits int
	exp      uint64
}

func (i rateLimitItem) marshal() []byte {
	b := make([]byte, 0, 48)
	b = append(b, 0x83, 0xa8)
	b = append(b, "currHits"...)
	b = appendMsgpInt(b, i.currHits)
	b = append(b, 0xa8)
	b = append(b, "prevHits"...)
	b = appendMsgpInt(b, i.prevHits)
	b = append(b, 0xa3)
	b = append(b, "exp"...)
	return appendMsgpUint(b, i.exp)
}

func unmarshalRateLimitItem(b []byte) (rateLimitItem, bool) {
	var item rateLimitItem
	if len(b) == 0 || b[0]&0xf0 != 0x80 {
		return item, false
	}
	fields := int(b[0] & 0x0f)
	b = b[1:]
	for ; fields > 0; fields-- {
		if len(b) == 0 || b[0]&0xe0 != 0xa0 {
			return item, false
		}
		length := int(b[0] & 0x1f)
		if len(b) < 1+length {
			return item, false
		}
		key := string(b[1 : 1+length])
		b = b[1+length:]

		var ok bool
		switch key {
		case "currHits":
			item.currHits, b, ok = readMsgpInt(b)
		case "prevHits":
			item.prevHits, b, ok = readMsgpInt(b)
		case "exp":
			item.exp, b, ok = readMsgpUint(b)
		}
		if !ok {
			return item, false
		}
	}
	return item, true
}

func appendMsgpInt(b []byte, v int) []byte {
	return binary.BigEndian.AppendUint64(append(b, 0xd3), uint64(v))
}

func appendMsgpUint(b []byte, v uint64) []byte {
	return binary.BigEndian.AppendUint64(append(b, 0xcf), v)
}

func readMsgpInt(b []byte) (int, []byte, bool) {
	if len(b) == 0 {
		return 0, b, false
	}
	switch b[0] {
	case 0xd0:
		if len(b) < 2 {
			return 0, b, false
		}
		return int(int8(b[1])), b[2:], true
	case 0xd1:
		if len(b) < 3 {
			return 0, b, false
		}
		return int(int16(binary.BigEndian.Uint16(b[1:]))), b[3:], true
	case 0xd2:
		if len(b) < 5 {
			return 0, b, false
		}
		return int(int32(binary.BigEndian.Uint32(b[1:]))), b[5:], true
	case 0xd3:
		if len(b) < 9 {
			return 0, b, false
		}
		return int(int64(binary.BigEndian.Uint64(b[1:]))), b[9:], true
	}
	if b[0] < 0x80 {
		return int(b[0]), b[1:], true
	}
	if b[0] >= 0xe0 {
		return int(int8(b[0])), b[1:], true
	}
	v, rest, ok := readMsgpUint(b)
	return int(v), rest, ok
}

func readMsgpUint(b []byte) (uint64, []byte, bool) {
	if len(b) == 0 {
		return 0, b, false
	}
	switch b[0] {
	case 0xcc:
		if len(b) < 2 {
			return 0, b, false
		}
		return uint64(b[1]), b[2:], true
	case 0xcd:
		if len(b) < 3 {
			return 0, b, false
		}
		return uint64(binary.BigEndian.Uint16(b[1:])), b[3:], true
	case 0xce:
		if len(b) < 5 {
			return 0, b, false
		}
		return uint64(binary.BigEndian.Uint32(b[1:])), b[5:], true
	case 0xcf:
		if len(b) < 9 {
			return 0, b, false
		}
		return binary.BigEndian.Uint64(b[1:]), b[9:], true
	}
	if b[0] < 0x80 {
		return uint64(b[0]), b[1:], true
	}
	return 0, b, false
}

// RateLimit is the net/http port of Fiber's sliding-window limiter: same
// headers, same 429, same weighted window over a shared store.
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
	var mu sync.Mutex
	// when the shared store is unreachable, limits degrade to per-instance
	// instead of failing open
	fallback := NewMemoryRateLimitStore()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			ts := uint64(now().Unix())

			remaining, resetInSec := func() (int, uint64) {
				if taker, ok := store.(rateLimitTaker); ok {
					remaining, reset, err := taker.Take(key, max, expiration, ts)
					if err == nil {
						return remaining, reset
					}
				}
				if taker, ok := fallback.(rateLimitTaker); ok {
					remaining, reset, err := taker.Take(key, max, expiration, ts)
					if err == nil {
						return remaining, reset
					}
				}

				mu.Lock()
				defer mu.Unlock()

				item := getRateLimitItem(store, key)
				item, remaining, resetInSec := takeToken(item, max, expiration, ts)
				setRateLimitItem(store, key, item, time.Duration(resetInSec+expiration)*time.Second)
				return remaining, resetInSec
			}()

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

func getRateLimitItem(store RateLimitStore, key string) rateLimitItem {
	raw, err := store.Get(key)
	if err != nil || raw == nil {
		return rateLimitItem{}
	}
	item, ok := unmarshalRateLimitItem(raw)
	if !ok {
		return rateLimitItem{}
	}
	return item
}

func setRateLimitItem(store RateLimitStore, key string, item rateLimitItem, expiration time.Duration) {
	_ = store.Set(key, item.marshal(), expiration)
}
