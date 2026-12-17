package contracts

// ApiResponse is the envelope every JSON endpoint returns.
type ApiResponse[T any] struct {
	Data    T      `json:"data"`
	Message string `json:"message"`
	Success bool   `json:"success"`
}

// PaginationResponse is a page of documents plus its metadata.
type PaginationResponse[T any] struct {
	Docs            []T   `json:"docs"`
	Limit           int32 `json:"limit"`
	Count           int   `json:"count"`
	TotalDocs       int64 `json:"totalDocs"`
	Page            int32 `json:"page"`
	HasNextPage     bool  `json:"hasNextPage"`
	HasPreviousPage bool  `json:"hasPreviousPage"`
}
