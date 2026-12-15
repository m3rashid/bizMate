package utils

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

type bodyUnderTest struct {
	Name  string `json:"name" validate:"required"`
	Email string `json:"email" validate:"email"`
}

func TestParseBodyAndValidateHTTP(t *testing.T) {
	request := func(body string) *http.Request {
		return httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
	}

	t.Run("valid body", func(t *testing.T) {
		var parsed bodyUnderTest
		if err := ParseBodyAndValidateHTTP(request(`{"name":"a","email":"a@b.co"}`), &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed.Name != "a" || parsed.Email != "a@b.co" {
			t.Fatalf("unexpected parsed body: %+v", parsed)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		var parsed bodyUnderTest
		if err := ParseBodyAndValidateHTTP(request(`{`), &parsed); err == nil {
			t.Fatal("expected an error for a malformed body")
		}
	})

	t.Run("validation error", func(t *testing.T) {
		var parsed bodyUnderTest
		if err := ParseBodyAndValidateHTTP(request(`{"email":"nope"}`), &parsed); err == nil {
			t.Fatal("expected an error for a missing required field")
		}
	})
}

func TestRouteAppliesMiddlewareInOrder(t *testing.T) {
	mux := http.NewServeMux()
	order := []string{}
	middleware := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}

	Route(mux, "GET /x", func(w http.ResponseWriter, r *http.Request) error {
		order = append(order, "handler")
		return nil
	}, middleware("first"), middleware("second"))

	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))

	want := []string{"first", "second", "handler"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}
