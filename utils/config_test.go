package utils

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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

// A production server behind the proxy but without TRUSTED_PROXIES sees one IP
// for every client, collapsing the rate limiter into a single bucket, so it
// must refuse to start (MD-81). ValidateAPIEnv exits the process, hence the
// re-executed test binary.
func TestProductionStartupRequiresTrustedProxies(t *testing.T) {
	if os.Getenv("SETUP_ENV_HELPER") == "1" {
		SetupEnv()
		ValidateAPIEnv()
		return
	}
	run := func(trustedProxies string) (string, error) {
		cmd := exec.Command(os.Args[0], "-test.run=TestProductionStartupRequiresTrustedProxies")
		cmd.Env = append(os.Environ(),
			"SETUP_ENV_HELPER=1",
			"SERVER_MODE=production",
			"TRUSTED_PROXIES="+trustedProxies,
			"SESSION_SECRET="+strings.Repeat("s", 32),
			"TWO_FACTOR_ENCRYPTION_KEY="+strings.Repeat("k", 32),
			"MAILER_EMAIL=mailer@example.com",
			"FRONTEND_URL=https://app.example.com",
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	output, err := run("")
	if err == nil {
		t.Fatal("production startup without TRUSTED_PROXIES must exit")
	}
	if !strings.Contains(output, "TRUSTED_PROXIES") {
		t.Fatalf("the failure should name TRUSTED_PROXIES, got: %s", output)
	}

	if output, err := run("127.0.0.1"); err != nil {
		t.Fatalf("production startup with a trusted proxy must succeed: %v\n%s", err, output)
	}
}

// 2FA secrets and challenges are keyed off TWO_FACTOR_ENCRYPTION_KEY: starting
// without it would silently use predictable key material, so every environment
// (development included) must refuse to start.
func TestStartupRequiresTwoFactorEncryptionKey(t *testing.T) {
	if os.Getenv("SETUP_ENV_2FA_HELPER") == "1" {
		SetupEnv()
		ValidateAPIEnv()
		return
	}
	run := func(key string) (string, error) {
		cmd := exec.Command(os.Args[0], "-test.run=TestStartupRequiresTwoFactorEncryptionKey")
		cmd.Env = append(os.Environ(),
			"SETUP_ENV_2FA_HELPER=1",
			"SERVER_MODE=development",
			"TRUSTED_PROXIES=127.0.0.1",
			"SESSION_SECRET="+strings.Repeat("s", 32),
			"TWO_FACTOR_ENCRYPTION_KEY="+key,
			"FRONTEND_URL=http://localhost:3000",
		)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	output, err := run("")
	if err == nil {
		t.Fatal("startup without TWO_FACTOR_ENCRYPTION_KEY must exit")
	}
	if !strings.Contains(output, "TWO_FACTOR_ENCRYPTION_KEY") {
		t.Fatalf("the failure should name TWO_FACTOR_ENCRYPTION_KEY, got: %s", output)
	}

	if output, err := run(strings.Repeat("k", 32)); err != nil {
		t.Fatalf("startup with TWO_FACTOR_ENCRYPTION_KEY must succeed: %v\n%s", err, output)
	}
}

// Each binary passes its own env file, so SetupEnv must load every path it is
// given and ignore a file that does not exist (deployment exports the vars).
func TestSetupEnvLoadsGivenPaths(t *testing.T) {
	t.Setenv("FRONTEND_URL", "http://localhost:3000")
	envFile := filepath.Join(t.TempDir(), ".env.local")
	if err := os.WriteFile(envFile, []byte("BIZMATE_SETUP_ENV_TEST=loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	SetupEnv(envFile, filepath.Join(t.TempDir(), "missing.env"))

	if got := os.Getenv("BIZMATE_SETUP_ENV_TEST"); got != "loaded" {
		t.Fatalf("env file not loaded: got %q", got)
	}
}
