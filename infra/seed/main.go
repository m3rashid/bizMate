// Command seed builds the deterministic dataset the E2E stack and local dev
// run against: it applies the goose migrations, bulk-loads Postgres and Mongo,
// writes fixtures.json for Playwright, and (when E2E_SEED_READY_FILE is set)
// touches the seed container's ready marker.
package main

import (
	"context"
	"database/sql"
	"log"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"bizMate/utils"

	"github.com/brianvoe/gofakeit/v7"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	started := time.Now()
	utils.SetupEnv("cmd/api/.env.local")

	// the seeder applies migrations and inserts accounts with a known password:
	// it must never touch a real deployment. The E2E/dev stacks point at local
	// service names; anything else needs an explicit opt-in.
	if utils.Env.IsProduction != nil && *utils.Env.IsProduction {
		log.Fatal("refusing to seed: SERVER_MODE=production. The seeder creates known-password accounts")
	}
	if os.Getenv("E2E_SEED_ALLOW_REMOTE") != "true" {
		if host := postgresHost(utils.Env.PostgresUrl); !isLocalDatabaseHost(host) {
			log.Fatalf("refusing to seed non-local database %q (set E2E_SEED_ALLOW_REMOTE=true to override)", host)
		}
	}
	if len(utils.Env.SessionSecret) < 32 {
		log.Fatal("SESSION_SECRET must be at least 32 characters: the seeded invite and reset links are signed with it")
	}

	scale := envInt("E2E_SEED_SCALE", defaultScale)
	if scale < 1 {
		log.Fatalf("E2E_SEED_SCALE must be a positive integer, got %d", scale)
	}
	seed := envInt64("E2E_SEED", defaultSeed)
	if seed < 0 {
		log.Fatalf("E2E_SEED must be a non-negative integer, got %d", seed)
	}
	migrationsDir := envString("E2E_MIGRATIONS_DIR", filepath.Join("db", "migrations"))
	fixturesPath := envString("E2E_FIXTURES_PATH", "fixtures.json")
	readyFile := os.Getenv("E2E_SEED_READY_FILE")

	password := utils.Env.SeedDefaultPassword
	if password == "" {
		password = "password123"
	}
	// One hash shared by every seeded account: bcrypt at the app's cost (14)
	// takes ~a second, and hashing 10k users individually would take hours.
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	if err != nil {
		log.Fatalf("hash seed password: %v", err)
	}

	if err := runMigrations(utils.Env.PostgresUrl, migrationsDir); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	ctx := context.Background()
	pool, err := utils.GetPostgresDB()
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	mongoDB, err := utils.GetMongoDB()
	if err != nil {
		log.Fatalf("connect mongo: %v", err)
	}

	ds := buildDataset(scale, seed, time.Now(), password, string(passwordHash))
	log.Printf(
		"seeding %d× dataset (seed %d): %d users, %d workspaces, %d forms, %d form responses, %d calendar events, %d activity logs",
		scale, seed, len(ds.Users), len(ds.Workspaces), len(ds.Forms),
		baseFormResponses*scale, len(ds.CalendarEvents), baseActivityLogs*scale,
	)

	if err := seedPostgres(ctx, pool, ds); err != nil {
		log.Fatalf("seed postgres: %v", err)
	}
	if err := seedFormResponses(ctx, pool, ds, rand.New(rand.NewSource(ds.Seed+1)), gofakeit.New(uint64(ds.Seed+1))); err != nil {
		log.Fatalf("seed form responses: %v", err)
	}
	if err := seedMongo(ctx, mongoDB, ds); err != nil {
		log.Fatalf("seed mongo: %v", err)
	}

	values, err := buildFixtures(ds)
	if err != nil {
		log.Fatalf("build fixtures: %v", err)
	}
	if err := writeFixtures(fixturesPath, values); err != nil {
		log.Fatalf("write fixtures: %v", err)
	}

	if readyFile != "" {
		if err := os.WriteFile(readyFile, []byte("ready\n"), 0o644); err != nil {
			log.Fatalf("write ready marker: %v", err)
		}
	}

	log.Printf("seed complete in %s; fixtures written to %s", time.Since(started).Round(time.Millisecond), fixturesPath)
}

func runMigrations(uri, dir string) error {
	db, err := sql.Open("pgx", uri)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(db, dir)
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// postgresHost extracts the host from a postgres URI, or "" when it cannot.
func postgresHost(uri string) string {
	parsed, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// isLocalDatabaseHost allows only the service names the dev and E2E compose
// stacks use, so the seeder cannot reach a remote database by accident.
func isLocalDatabaseHost(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1", "postgres", "postgresdb":
		return true
	}
	return false
}

func envInt(key string, fallback int) int {
	return int(envInt64(key, int64(fallback)))
}

func envInt64(key string, fallback int64) int64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		log.Fatalf("%s must be an integer, got %q", key, value)
	}
	return parsed
}
