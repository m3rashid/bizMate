package dbx

import (
	"sync"
	"time"
)

type localCacheItem[Value any] struct {
	value      Value
	expiration time.Time
}

// LocalCache is a bounded, instance-local map: entries expire on read and when a full cache takes a write.
type LocalCache[Key comparable, Value any] struct {
	mu      sync.Mutex
	maxSize int
	ttl     time.Duration
	items   map[Key]localCacheItem[Value]
}

func NewLocalCache[Key comparable, Value any](maxSize int, ttl time.Duration) *LocalCache[Key, Value] {
	return &LocalCache[Key, Value]{
		maxSize: maxSize,
		ttl:     ttl,
		items:   make(map[Key]localCacheItem[Value]),
	}
}

func (c *LocalCache[Key, Value]) Get(key Key) (Value, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	item, found := c.items[key]
	if !found {
		var zero Value
		return zero, false
	}
	if time.Now().After(item.expiration) {
		delete(c.items, key)
		var zero Value
		return zero, false
	}
	return item.value, true
}

func (c *LocalCache[Key, Value]) Set(key Key, value Value) {
	c.mu.Lock()
	defer c.mu.Unlock()

	expiration := time.Now().Add(c.ttl)
	if _, found := c.items[key]; found {
		c.items[key] = localCacheItem[Value]{value: value, expiration: expiration}
		return
	}

	if len(c.items) >= c.maxSize {
		now := time.Now()
		for k, item := range c.items {
			if now.After(item.expiration) {
				delete(c.items, k)
			}
		}
	}
	if len(c.items) >= c.maxSize {
		// hard cap: evict one entry instead of rejecting the write; the evicted key only loses a cached copy.
		for k := range c.items {
			delete(c.items, k)
			break
		}
	}

	c.items[key] = localCacheItem[Value]{value: value, expiration: expiration}
}

func (c *LocalCache[Key, Value]) Delete(key Key) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, key)
}
