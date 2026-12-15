package utils

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
)

func TestMetricsMiddlewareRecordsRequests(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := newHTTPMetrics(registry, "testApp")

	var inFlightDuringRequest float64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workspaces/{workspaceId}/tasks", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("GET /boom", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc("GET /default", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /slow", func(http.ResponseWriter, *http.Request) {
		inFlightDuringRequest = testutil.ToFloat64(metrics.requestsInFlight.WithLabelValues(http.MethodGet))
	})
	handler := metrics.middleware(mux)

	for _, target := range []string{
		"/api/workspaces/42/tasks",
		"/api/workspaces/42/tasks",
		"/boom",
		"/default",
		"/slow",
		"/missing",
	} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	}

	expected := `
# HELP http_requests_total Count all http requests by status code, method and path.
# TYPE http_requests_total counter
http_requests_total{method="GET",path="/api/workspaces/{workspaceId}/tasks",service="testApp",status_code="201"} 2
http_requests_total{method="GET",path="/boom",service="testApp",status_code="500"} 1
http_requests_total{method="GET",path="/default",service="testApp",status_code="200"} 1
http_requests_total{method="GET",path="/slow",service="testApp",status_code="200"} 1
`
	if err := testutil.CollectAndCompare(metrics.requestsTotal, strings.NewReader(expected), "http_requests_total"); err != nil {
		t.Fatal(err)
	}

	if inFlightDuringRequest != 1 {
		t.Fatalf("in-flight gauge during request = %v, want 1", inFlightDuringRequest)
	}
	if got := testutil.ToFloat64(metrics.requestsInFlight.WithLabelValues(http.MethodGet)); got != 0 {
		t.Fatalf("in-flight gauge after requests = %v, want 0", got)
	}
	if got := testutil.CollectAndCount(metrics.requestDuration); got != 4 {
		t.Fatalf("duration series = %d, want 4", got)
	}
}

func TestMetricsMiddlewareHistogramBuckets(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := newHTTPMetrics(registry, "testApp")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(http.ResponseWriter, *http.Request) {})
	metrics.middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/items/7", nil))

	histogram := gatherMetricsHistogram(t, registry)
	bounds := make([]float64, 0, len(histogram.Bucket))
	for _, bucket := range histogram.Bucket {
		bounds = append(bounds, bucket.GetUpperBound())
	}
	want := []float64{
		0.000000001, 0.000000002, 0.000000005, 0.00000001, 0.00000002,
		0.00000005, 0.0000001, 0.0000002, 0.0000005, 0.000001,
		0.000002, 0.000005, 0.00001, 0.00002, 0.00005,
		0.0001, 0.0002, 0.0005, 0.001, 0.002,
		0.005, 0.01, 0.02, 0.05, 0.1,
		0.2, 0.5, 1.0, 2.0, 5.0,
		10.0, 15.0, 20.0, 30.0, 60.0,
	}
	if !slices.Equal(bounds, want) {
		t.Fatalf("buckets = %v, want %v", bounds, want)
	}
	if got := histogram.GetSampleCount(); got != 1 {
		t.Fatalf("sample count = %d, want 1", got)
	}
}

func TestMetricsHandlerServesMiddlewareMetrics(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(http.ResponseWriter, *http.Request) {})
	MetricsMiddleware("handlerApp")(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ping", nil))

	recorder := httptest.NewRecorder()
	MetricsHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := recorder.Body.String()

	for _, want := range []string{
		`http_requests_total{method="GET",path="/ping",service="handlerApp",status_code="200"}`,
		`http_request_duration_seconds_bucket{method="GET",path="/ping",service="handlerApp",status_code="200",le="0.001"}`,
		`http_requests_in_progress_total{method="GET",service="handlerApp"}`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics body missing %q:\n%s", want, body)
		}
	}
}

func gatherMetricsHistogram(t *testing.T, registry *prometheus.Registry) *dto.Histogram {
	t.Helper()
	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, family := range families {
		if family.GetName() != "http_request_duration_seconds" {
			continue
		}
		if len(family.Metric) != 1 {
			t.Fatalf("histogram series = %d, want 1", len(family.Metric))
		}
		return family.Metric[0].GetHistogram()
	}
	t.Fatal("http_request_duration_seconds not gathered")
	return nil
}
