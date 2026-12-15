package utils

import (
	"net/http"
	"strings"
)

// CORS mirrors Fiber's cors middleware for the app's static-origin setup.
// shortcut: explicit origins only (no "*" wildcard), add when a deployment needs one.
func CORS(allowedOrigins []string, allowCredentials bool) func(http.Handler) http.Handler {
	origins := make([]string, 0, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origins = append(origins, strings.TrimSuffix(strings.ToLower(strings.TrimSpace(origin)), "/"))
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := w.Header()
			origin := strings.ToLower(r.Header.Get("Origin"))

			if origin == "" {
				header.Add("Vary", "Origin")
				next.ServeHTTP(w, r)
				return
			}

			// OPTIONS without Access-Control-Request-Method is not a CORS preflight
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") == "" {
				header.Add("Vary", "Origin")
				next.ServeHTTP(w, r)
				return
			}

			allowOrigin := ""
			for _, allowed := range origins {
				if allowed == origin {
					allowOrigin = origin
					break
				}
			}

			if r.Method != http.MethodOptions {
				header.Add("Vary", "Origin")
				setCORSHeaders(header, r, allowOrigin, "", allowCredentials)
				next.ServeHTTP(w, r)
				return
			}

			header.Add("Vary", "Access-Control-Request-Method")
			header.Add("Vary", "Access-Control-Request-Headers")
			header.Add("Vary", "Origin")
			setCORSHeaders(header, r, allowOrigin, "GET,POST,HEAD,PUT,DELETE,PATCH", allowCredentials)
			w.WriteHeader(http.StatusNoContent)
		})
	}
}

func setCORSHeaders(header http.Header, r *http.Request, allowOrigin, allowMethods string, allowCredentials bool) {
	if allowOrigin != "" {
		header.Set("Access-Control-Allow-Origin", allowOrigin)
		if allowCredentials {
			header.Set("Access-Control-Allow-Credentials", "true")
		}
	}

	if allowMethods != "" {
		header.Set("Access-Control-Allow-Methods", allowMethods)
	}

	if requested := r.Header.Get("Access-Control-Request-Headers"); requested != "" {
		header.Set("Access-Control-Allow-Headers", requested)
	}
}
