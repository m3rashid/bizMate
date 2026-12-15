package utils

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime/debug"
)

var recoverLog io.Writer = os.Stderr

// Recover renders a panic as the standard 500 envelope. The panic value and
// stack only reach stderr, never the client.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			_, _ = fmt.Fprintf(recoverLog, "panic: %v\n\n%s\n", recovered, debug.Stack())
			WriteError(w, r, fmt.Errorf("%v", recovered))
		}()
		next.ServeHTTP(w, r)
	})
}
