package dbx

import (
	"bizMate/internal/platform/env"
	"os"
	"testing"
	"time"
)

func TestPostgresPoolIsConfigured(t *testing.T) {
	if env.Env.PostgresUrl == "" {
		// plain unit runs have no loaded env; CI/local can supply the URI
		original := env.Env.PostgresUrl
		env.Env.PostgresUrl = os.Getenv("POSTGRES_URI")
		t.Cleanup(func() { env.Env.PostgresUrl = original })
	}
	if env.Env.PostgresUrl == "" {
		t.Skip("POSTGRES_URI not set")
	}
	pool, err := GetPostgresDB()
	if err != nil {
		t.Fatal(err)
	}
	defer ClosePostgresDB()

	config := pool.Config()
	if config.MaxConns < 4 {
		t.Fatalf("max conns = %d, want an explicit pool size", config.MaxConns)
	}
	if config.ConnConfig.RuntimeParams["statement_timeout"] == "" {
		t.Fatal("statement_timeout must be set on every connection")
	}
}

func TestPostgresPoolCloseIsIdempotent(t *testing.T) {
	// closing a never-opened pool must not create one or panic
	ClosePostgresDB()
	ClosePostgresDB()

	if env.Env.PostgresUrl == "" {
		return
	}
	pool, err := GetPostgresDB()
	if err != nil {
		t.Fatal(err)
	}
	pool.Config().MaxConnLifetime = time.Hour // touch the handle before closing
	ClosePostgresDB()
}
