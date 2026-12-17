package dbx

import (
	"bizMate/env"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IsUniqueViolation reports a Postgres unique constraint violation (23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var (
	postgresDbPool *pgxpool.Pool
	postgresMu     sync.Mutex
)

// defaultStatementTimeout bounds every SQL statement, so a slow query never holds a pool connection forever.
const defaultStatementTimeout = "30s"

func GetPostgresDB() (*pgxpool.Pool, error) {
	postgresMu.Lock()
	defer postgresMu.Unlock()

	if postgresDbPool == nil {
		pool, err := getPostgresDbConnection()
		if err != nil {
			return nil, err
		}
		postgresDbPool = pool
	}

	return postgresDbPool, nil
}

// ClosePostgresDB releases the pool on shutdown; no-op when it was never opened.
func ClosePostgresDB() {
	postgresMu.Lock()
	defer postgresMu.Unlock()

	if postgresDbPool != nil {
		postgresDbPool.Close()
		postgresDbPool = nil
	}
}

func getPostgresDbConnection() (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(env.Env.PostgresUrl)
	if err != nil {
		return nil, err
	}

	// explicit sizing: the pgx default (max(4, NumCPU)) starves a server that runs several queries per request
	// explicit sizing: the pgx default (max(4, NumCPU)) starves a server that runs several queries per request.
	// Tests build Environment literals without these fields, so fall back to the documented defaults.
	maxConns, minConns := env.Env.PostgresMaxConns, env.Env.PostgresMinConns
	if maxConns < 1 {
		maxConns = 20
	}
	if minConns < 0 || minConns > maxConns {
		minConns = 2
	}
	config.MaxConns = int32(maxConns)
	config.MinConns = int32(minConns)
	config.MaxConnLifetime = time.Hour
	config.MaxConnIdleTime = 5 * time.Minute
	config.HealthCheckPeriod = time.Minute
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = map[string]string{}
	}
	statementTimeout := env.Env.PostgresStatementTimeout
	if statementTimeout == "" {
		statementTimeout = defaultStatementTimeout
	}
	config.ConnConfig.RuntimeParams["statement_timeout"] = statementTimeout

	return pgxpool.NewWithConfig(context.Background(), config)
}
