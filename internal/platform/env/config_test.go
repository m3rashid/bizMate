package env

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

func TestRateLimitMaxFromEnv(t *testing.T) {
	t.Setenv("RATE_LIMIT_MAX", "")
	if got := RateLimitMax(); got != 100 {
		t.Fatalf("default max: got %d, want 100", got)
	}
	t.Setenv("RATE_LIMIT_MAX", "100000")
	if got := RateLimitMax(); got != 100000 {
		t.Fatalf("override max: got %d, want 100000", got)
	}
	t.Setenv("RATE_LIMIT_MAX", "not-a-number")
	if got := RateLimitMax(); got != 100 {
		t.Fatalf("invalid max: got %d, want fallback 100", got)
	}
}

// Without TRUSTED_PROXIES clients collapse to one IP, so ValidateAPIEnv must refuse to start (MD-81); it exits, hence re-exec.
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

// 2FA keys off TWO_FACTOR_ENCRYPTION_KEY: without it key material is predictable, so every environment must refuse to start.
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

// Each binary passes its own env file, so SetupEnv must load every path and ignore missing ones (deployment exports vars).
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

// Every variable the env package reads must be documented in cmd/api/.env.sample,
// so a new setting cannot land as an undocumented silent default.
func TestEnvKeysAreDocumented(t *testing.T) {
	configSrc, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	sample, err := os.ReadFile(filepath.Join("..", "..", "..", "cmd", "api", ".env.sample"))
	if err != nil {
		t.Fatal(err)
	}

	documented := map[string]bool{}
	keyLine := regexp.MustCompile(`^\s*#?\s*([A-Z][A-Z0-9_]*)=`)
	for _, line := range strings.Split(string(sample), "\n") {
		if match := keyLine.FindStringSubmatch(line); match != nil {
			documented[match[1]] = true
		}
	}

	readKey := regexp.MustCompile(`getEnv(?:Int|Duration)?\("([A-Z0-9_]+)"`)
	missing := []string{}
	for _, match := range readKey.FindAllStringSubmatch(string(configSrc), -1) {
		if !documented[match[1]] {
			missing = append(missing, match[1])
		}
	}
	if len(missing) > 0 {
		t.Fatalf("env vars read by config.go but missing from cmd/api/.env.sample: %v", missing)
	}
}
