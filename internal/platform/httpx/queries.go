package httpx

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
)

const queriesContextKey contextKey = "queries"

// queryHandle resolves the pool on first use: unauthenticated requests never touch the database.
type queryHandle struct {
	once    sync.Once
	queries *repository.Queries
	err     error
}

func (h *queryHandle) resolve() (*repository.Queries, error) {
	h.once.Do(func() {
		pool, err := dbx.GetPostgresDB()
		if err != nil {
			h.err = err
			return
		}
		h.queries = repository.New(pool)
	})
	return h.queries, h.err
}

// Queries installs a lazy repository handle on the request context; Route applies it to every route.
func Queries(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handle, _ := r.Context().Value(queriesContextKey).(*queryHandle); handle == nil {
			r = r.WithContext(context.WithValue(r.Context(), queriesContextKey, &queryHandle{}))
		}
		next.ServeHTTP(w, r)
	})
}

// QueriesFromContext returns the request-scoped queries, resolving the pool on first use.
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
	handle, _ := ctx.Value(queriesContextKey).(*queryHandle)
	if handle == nil {
		return nil, errors.New("no request-scoped queries")
	}
	return handle.resolve()
}
