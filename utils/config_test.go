package utils

import "testing"

func TestFrontendOriginFromURL(t *testing.T) {
	origin, err := frontendOriginFromURL("https://APP.example.com:8443/app")
	if err != nil {
		t.Fatal(err)
	}
	if origin != "https://app.example.com:8443" {
		t.Fatalf("got %q", origin)
	}
	for _, invalid := range []string{"", "localhost:3000", "https://", "ftp://app.example.com"} {
		if _, err := frontendOriginFromURL(invalid); err == nil {
			t.Errorf("expected invalid frontend URL %q to fail", invalid)
		}
	}
}

func TestFiberTrustsOnlyConfiguredProxyAddresses(t *testing.T) {
	Env.TrustedProxies = []string{"127.0.0.1"}
	config := getFiberConfig()
	if !config.EnableTrustedProxyCheck || !config.EnableIPValidation || config.ProxyHeader != "X-Forwarded-For" {
		t.Fatal("Fiber proxy IP resolution must be validated and trust-checked")
	}
	if len(config.TrustedProxies) != 1 || config.TrustedProxies[0] != "127.0.0.1" {
		t.Fatalf("unexpected trusted proxies: %v", config.TrustedProxies)
	}
}

func TestRateLimitMaxFromEnv(t *testing.T) {
	t.Setenv("RATE_LIMIT_MAX", "")
	if got := getRateLimitConfig().Max; got != 100 {
		t.Fatalf("default max: got %d, want 100", got)
	}
	t.Setenv("RATE_LIMIT_MAX", "100000")
	if got := getRateLimitConfig().Max; got != 100000 {
		t.Fatalf("override max: got %d, want 100000", got)
	}
	t.Setenv("RATE_LIMIT_MAX", "not-a-number")
	if got := getRateLimitConfig().Max; got != 100 {
		t.Fatalf("invalid max: got %d, want fallback 100", got)
	}
}

func TestCorsUsesConfiguredFrontendOrigin(t *testing.T) {
	Env.FrontendOrigin = "https://app.example.com"
	config := getCorsConfig()
	if !config.AllowCredentials || config.AllowOrigins != Env.FrontendOrigin {
		t.Fatalf("unexpected CORS config: %#v", config)
	}
}
