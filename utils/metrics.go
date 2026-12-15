package utils

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	metricsOnce      sync.Once
	metricsRegistry  = prometheus.NewRegistry()
	metricsCollector *httpMetrics
)

// MetricsMiddleware records the same http_* metrics fiberprometheus exposed,
// so existing dashboards keep working after the net/http migration.
func MetricsMiddleware(appName string) func(http.Handler) http.Handler {
	metricsOnce.Do(func() {
		metricsCollector = newHTTPMetrics(metricsRegistry, appName)
	})
	return metricsCollector.middleware
}

// MetricsHandler serves the registry MetricsMiddleware writes to.
func MetricsHandler() http.Handler {
	return promhttp.HandlerFor(metricsRegistry, promhttp.HandlerOpts{EnableOpenMetrics: true})
}

type httpMetrics struct {
	requestsTotal    *prometheus.CounterVec
	requestDuration  *prometheus.HistogramVec
	requestsInFlight *prometheus.GaugeVec
}

func newHTTPMetrics(registry prometheus.Registerer, appName string) *httpMetrics {
	constLabels := prometheus.Labels{}
	if appName != "" {
		constLabels["service"] = appName
	}
	labels := []string{"status_code", "method", "path"}

	return &httpMetrics{
		requestsTotal: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name:        "http_requests_total",
			Help:        "Count all http requests by status code, method and path.",
			ConstLabels: constLabels,
		}, labels),
		requestDuration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name:        "http_request_duration_seconds",
			Help:        "Duration of all HTTP requests by status code, method and path.",
			ConstLabels: constLabels,
			Buckets: []float64{
				0.000000001, 0.000000002, 0.000000005, 0.00000001, 0.00000002,
				0.00000005, 0.0000001, 0.0000002, 0.0000005, 0.000001,
				0.000002, 0.000005, 0.00001, 0.00002, 0.00005,
				0.0001, 0.0002, 0.0005, 0.001, 0.002,
				0.005, 0.01, 0.02, 0.05, 0.1,
				0.2, 0.5, 1.0, 2.0, 5.0,
				10.0, 15.0, 20.0, 30.0, 60.0,
			},
		}, labels),
		requestsInFlight: promauto.With(registry).NewGaugeVec(prometheus.GaugeOpts{
			Name:        "http_requests_in_progress_total",
			Help:        "All the requests in progress",
			ConstLabels: constLabels,
		}, []string{"method"}),
	}
}

func (m *httpMetrics) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// the method is a client-controlled token: normalize it or
		// unauthenticated traffic can create unbounded gauge series
		method := r.Method
		switch method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		default:
			method = "OTHER"
		}
		m.requestsInFlight.WithLabelValues(method).Inc()
		defer m.requestsInFlight.WithLabelValues(method).Dec()

		start := time.Now()
		writer := &logResponseWriter{ResponseWriter: w}
		next.ServeHTTP(writer, r)

		path := metricsPath(r)
		if path == "" {
			return
		}
		status := writer.status
		if status == 0 {
			status = http.StatusOK
		}
		statusCode := strconv.Itoa(status)
		m.requestsTotal.WithLabelValues(statusCode, method, path).Inc()
		m.requestDuration.WithLabelValues(statusCode, method, path).Observe(time.Since(start).Seconds())
	})
}

// metricsPath is fiberprometheus' route path in net/http terms: the matched
// ServeMux pattern without its method or host. Unmatched requests are skipped,
// and traffic on a catch-all is bucketed under "/" rather than its raw path so
// path parameters cannot explode the series count.
func metricsPath(r *http.Request) string {
	pattern := r.Pattern
	if i := strings.IndexByte(pattern, ' '); i >= 0 {
		pattern = pattern[i+1:]
	}
	if i := strings.IndexByte(pattern, '/'); i > 0 {
		pattern = pattern[i:]
	}
	if pattern == "" {
		return ""
	}
	pattern = strings.TrimRight(pattern, "/")
	if pattern == "" {
		return "/"
	}
	return pattern
}
