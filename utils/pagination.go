package utils

import (
	"net/http"
	"strconv"

	"bizMate/contracts"
)

type PaginationResponse[T any] struct {
	contracts.PaginationResponse[T]
}

// ParsePagination reads the page/limit query with the shared defaults.
func ParsePagination(r *http.Request, maxLimit int32) (page int32, limit int32) {
	query := r.URL.Query()
	rawPage, _ := strconv.ParseInt(query.Get("page"), 10, 32)
	rawLimit, _ := strconv.ParseInt(query.Get("limit"), 10, 32)

	// clamp instead of trusting the client: a negative page or limit reached
	// SQL as a negative OFFSET/LIMIT and turned into a 500
	page = int32(rawPage)
	if page < 1 {
		page = 1
	}
	limit = int32(rawLimit)
	if limit < 1 {
		limit = 10
	}
	if maxLimit > 0 && limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}

func (pgRes *PaginationResponse[T]) ParseQueryHTTP(r *http.Request, maxLimit int32) error {
	pgRes.Page, pgRes.Limit = ParsePagination(r, maxLimit)
	return nil
}

func (pgRes *PaginationResponse[T]) BuildPaginationResponse() {
	pgRes.Count = len(pgRes.Docs)
	pgRes.HasNextPage = pgRes.TotalDocs > int64(pgRes.Limit*pgRes.Page)
	pgRes.HasPreviousPage = pgRes.Page > 1
	if pgRes.Docs == nil {
		pgRes.Docs = []T{}
	}
}
