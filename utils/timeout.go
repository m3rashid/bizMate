package utils

import (
	"context"
	"net/http"
	"time"
)

// Timeout bounds the request context so handlers and DB calls stop at the
// deadline. It deliberately does not buffer the response, so it is safe to
// wrap streaming routes.
func Timeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
