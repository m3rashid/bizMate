package utils

import (
	"net/http"
	"strings"

	"bizMate/i18n"
)

// CSRF is the net/http port of CheckCSRFForCookieAuth: unsafe requests that
// carry the auth cookie must come from the configured frontend origin.
func CSRF(frontendOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			if cookie, err := r.Cookie("token"); err != nil || cookie.Value == "" {
				next.ServeHTTP(w, r)
				return
			}

			origin := r.Header.Get("Origin")
			if origin == "" || !strings.EqualFold(origin, frontendOrigin) {
				WriteError(w, r, NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Invalid request origin")))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
