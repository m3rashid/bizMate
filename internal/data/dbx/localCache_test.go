package dbx

import (
	"testing"
	"time"
)

func TestLocalCacheExpiresAndBounds(t *testing.T) {
	cache := NewLocalCache[string, int](2, 10*time.Millisecond)

	cache.Set("a", 1)
	if value, ok := cache.Get("a"); !ok || value != 1 {
		t.Fatalf("get(a) = %d, %v; want 1, true", value, ok)
	}

	time.Sleep(15 * time.Millisecond)
	if _, ok := cache.Get("a"); ok {
		t.Fatal("expired entry must be dropped")
	}

	cache.Set("a", 1)
	cache.Set("b", 2)
	cache.Set("c", 3) // at the cap, one entry is evicted
	if _, ok := cache.Get("c"); !ok {
		t.Fatal("the newest entry must survive the eviction")
	}
	if count := len(cache.items); count > 2 {
		t.Fatalf("cache grew past the cap: %d", count)
	}
}

func TestLocalCacheDelete(t *testing.T) {
	cache := NewLocalCache[string, int](10, time.Minute)
	cache.Set("a", 1)
	cache.Delete("a")
	if _, ok := cache.Get("a"); ok {
		t.Fatal("deleted entry must be gone")
	}
	if _, ok := cache.Get("missing"); ok {
		t.Fatal("unknown key must miss")
	}
}
