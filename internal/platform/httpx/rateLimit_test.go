package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeClock struct {
	current time.Time
}

func (c *fakeClock) now() time.Time {
	return c.current
}

func (c *fakeClock) advance(d time.Duration) {
	c.current = c.current.Add(d)
}

func newRateLimitHandler(max int, window time.Duration, store RateLimitStore, clock *fakeClock) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	keyFn := func(r *http.Request) string { return r.RemoteAddr }
	return rateLimit(max, window, keyFn, store, clock.now)(next)
}

func serveRateLimit(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

func TestRateLimitAllowsMaxThenRejects(t *testing.T) {
	clock := &fakeClock{current: time.Unix(1000, 0)}
	handler := newRateLimitHandler(2, time.Minute, NewMemoryRateLimitStore(), clock)

	for i := 1; i <= 2; i++ {
		if rec := serveRateLimit(handler); rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, rec.Code)
		}
	}

	rec := serveRateLimit(handler)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "60" {
		t.Fatalf("Retry-After = %q, want 60", got)
	}
	if got := rec.Header().Get("X-RateLimit-Limit"); got != "" {
		t.Fatalf("429 must not carry X-RateLimit-Limit, got %q", got)
	}
	if got := rec.Body.String(); got != "Too Many Requests" {
		t.Fatalf("body = %q, want %q", got, "Too Many Requests")
	}
}

func TestRateLimitHeaders(t *testing.T) {
	clock := &fakeClock{current: time.Unix(1000, 0)}
	handler := newRateLimitHandler(2, time.Minute, NewMemoryRateLimitStore(), clock)

	first := serveRateLimit(handler)
	if got := first.Header().Get("X-RateLimit-Limit"); got != "2" {
		t.Fatalf("X-RateLimit-Limit = %q, want 2", got)
	}
	if got := first.Header().Get("X-RateLimit-Remaining"); got != "1" {
		t.Fatalf("X-RateLimit-Remaining = %q, want 1", got)
	}
	if got := first.Header().Get("X-RateLimit-Reset"); got != "60" {
		t.Fatalf("X-RateLimit-Reset = %q, want 60", got)
	}

	second := serveRateLimit(handler)
	if got := second.Header().Get("X-RateLimit-Remaining"); got != "0" {
		t.Fatalf("X-RateLimit-Remaining = %q, want 0", got)
	}
}

func TestRateLimitWindowExpiry(t *testing.T) {
	clock := &fakeClock{current: time.Unix(1000, 0)}
	handler := newRateLimitHandler(2, time.Second, NewMemoryRateLimitStore(), clock)

	for i := 1; i <= 2; i++ {
		if rec := serveRateLimit(handler); rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, rec.Code)
		}
	}
	if rec := serveRateLimit(handler); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}

	clock.advance(2 * time.Second)

	for i := 1; i <= 2; i++ {
		if rec := serveRateLimit(handler); rec.Code != http.StatusOK {
			t.Fatalf("request %d after expiry: status = %d, want 200", i, rec.Code)
		}
	}
	if rec := serveRateLimit(handler); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status after expiry = %d, want 429", rec.Code)
	}
}

func TestRateLimitSharedStoreSharesBudget(t *testing.T) {
	clock := &fakeClock{current: time.Unix(1000, 0)}
	store := NewMemoryRateLimitStore()
	first := newRateLimitHandler(2, time.Minute, store, clock)
	second := newRateLimitHandler(2, time.Minute, store, clock)

	if rec := serveRateLimit(first); rec.Code != http.StatusOK {
		t.Fatalf("first handler: status = %d, want 200", rec.Code)
	}
	if rec := serveRateLimit(second); rec.Code != http.StatusOK {
		t.Fatalf("second handler: status = %d, want 200", rec.Code)
	}
	if rec := serveRateLimit(first); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429 once the shared budget is spent", rec.Code)
	}
}

func TestRateLimitItemRoundTrip(t *testing.T) {
	item := rateLimitItem{currHits: 2, prevHits: 1, exp: 256}

	roundTrip, ok := unmarshalRateLimitItem(item.marshal())
	if !ok || roundTrip != item {
		t.Fatalf("round trip = %+v ok=%v, want %+v", roundTrip, ok, item)
	}

	if _, ok := unmarshalRateLimitItem([]byte{0x83}); ok {
		t.Fatal("short input must not decode")
	}
}
