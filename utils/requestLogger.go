package utils

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Logger reproduces the Fiber logger line the API used before the net/http
// migration: time, status, latency, method, path and request id.
func Logger(out io.Writer) func(http.Handler) http.Handler {
	var mu sync.Mutex
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			writer := &logResponseWriter{ResponseWriter: w}
			next.ServeHTTP(writer, r)
			latency := time.Since(start)
			status := writer.status
			if status == 0 {
				status = http.StatusOK
			}

			mu.Lock()
			defer mu.Unlock()
			_, _ = fmt.Fprintf(out, "%s %d %13v %s %s req=%s\n",
				time.Now().Format("15:04:05"),
				status,
				latency,
				r.Method,
				r.URL.Path,
				writer.Header().Get(RequestIDHeader),
			)
		})
	}
}

type logResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *logResponseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *logResponseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

func (w *logResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
