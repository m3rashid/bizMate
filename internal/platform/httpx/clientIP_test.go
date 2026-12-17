package httpx

import (
	"bizMate/internal/platform/env"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	original := env.Env.TrustedProxies
	env.Env.TrustedProxies = []string{"10.0.0.0/8", "127.0.0.1", "::1"}
	t.Cleanup(func() { env.Env.TrustedProxies = original })

	tests := []struct {
		name      string
		remote    string
		forwarded string
		want      string
	}{
		{"trusted peer uses the first forwarded ip", "10.1.2.3:5000", "1.2.3.4, 10.0.0.1", "1.2.3.4"},
		{"client-supplied leftmost entry is ignored", "10.1.2.3:5000", "6.6.6.6, 1.2.3.4", "1.2.3.4"},
		{"trusted peer without header keeps its address", "10.1.2.3:5000", "", "10.1.2.3"},
		{"untrusted peer cannot spoof the header", "8.8.8.8:5000", "1.2.3.4", "8.8.8.8"},
		{"invalid forwarded entries are skipped", "127.0.0.1:5000", "garbage, 1.2.3.4", "1.2.3.4"},
		{"ipv6 peer is trusted", "[::1]:5000", "1.2.3.4", "1.2.3.4"},
		{"remote without port", "127.0.0.1", "", "127.0.0.1"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.RemoteAddr = test.remote
			if test.forwarded != "" {
				request.Header.Set("X-Forwarded-For", test.forwarded)
			}
			if got := ClientIP(request); got != test.want {
				t.Fatalf("ClientIP() = %q, want %q", got, test.want)
			}
		})
	}
}
