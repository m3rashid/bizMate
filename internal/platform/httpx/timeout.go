package httpx

import (
	"context"
	"net/http"
	"time"
)

// Timeout bounds the request context at the deadline; it buffers nothing, so streaming routes are safe to wrap.
func Timeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
