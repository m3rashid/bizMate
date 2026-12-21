package httpx

import (
	"context"
	"errors"
	"net/http"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
)

const queriesContextKey contextKey = "queries"

var errNoRequestQueries = errors.New("no request-scoped queries")

// Queries installs the repository handle on the request context; Route applies it to every route.
func Queries(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(queriesContextKey).(*repository.Queries); !ok {
			if pool, err := dbx.GetPostgresDB(); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), queriesContextKey, repository.New(pool)))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// QueriesFromContext returns the request-scoped queries.
// A database failure panics so Recover renders it as a 500; use QueriesFromContextErr to map it.
func QueriesFromContext(ctx context.Context) *repository.Queries {
	queries, err := QueriesFromContextErr(ctx)
	if err != nil {
		panic(err)
	}
	return queries
}

// QueriesFromContextErr is for callers that handle an unavailable database themselves (auth middleware).
func QueriesFromContextErr(ctx context.Context) (*repository.Queries, error) {
	queries, _ := ctx.Value(queriesContextKey).(*repository.Queries)
	if queries == nil {
		return nil, errNoRequestQueries
	}
	return queries, nil
}
