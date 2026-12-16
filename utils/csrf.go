package utils

import (
	"net/http"
	"strings"

	"bizMate/i18n"
)

// CSRF is the net/http port of CheckCSRFForCookieAuth: unsafe requests coming
// from a browser (they always carry Origin) must come from the configured
// frontend origin - including login/register, which have no auth cookie yet
// but are where a session gets created (login CSRF).
func CSRF(frontendOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}

			origin := r.Header.Get("Origin")
			if origin != "" {
				if !strings.EqualFold(origin, frontendOrigin) {
					WriteError(w, r, NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Invalid request origin")))
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			// no Origin: only a non-browser client without the auth cookie may pass
			if cookie, err := r.Cookie("token"); err == nil && cookie.Value != "" {
				WriteError(w, r, NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Invalid request origin")))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
