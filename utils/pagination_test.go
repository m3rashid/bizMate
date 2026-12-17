package utils

import (
	"net/http/httptest"
	"testing"
)

func TestParseQueryHTTP(t *testing.T) {
	tests := []struct {
		query     string
		wantPage  int32
		wantLimit int32
	}{
		{"", 1, 10},
		{"?page=2&limit=5", 2, 5},
		{"?limit=500", 1, 100},
		{"?page=abc&limit=xyz", 1, 10},
	}
	for _, test := range tests {
		response := PaginationResponse[any]{}
		request := httptest.NewRequest("GET", "/"+test.query, nil)
		response.ParseQueryHTTP(request, 100)
		if response.Page != test.wantPage || response.Limit != test.wantLimit {
			t.Fatalf("%q: page=%d limit=%d, want %d/%d", test.query, response.Page, response.Limit, test.wantPage, test.wantLimit)
		}
	}
}
