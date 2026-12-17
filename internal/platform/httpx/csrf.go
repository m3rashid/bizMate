package httpx

import (
	"net/http"
	"strings"

	"bizMate/internal/platform/i18n"
)

// CSRF: unsafe browser requests must come from the frontend origin, including login/register which create a session (login CSRF).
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
