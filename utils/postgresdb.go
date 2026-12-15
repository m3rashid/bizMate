package utils

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	postgresDbPool *pgxpool.Pool
	postgresMu     sync.Mutex
)

const NoRowsInResultSet = "no rows in result set"

// defaultStatementTimeout bounds every SQL statement, so a slow query can
// never hold a pool connection (or the request that started it) forever.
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

// ClosePostgresDB releases the pool on shutdown; it is a no-op when the pool
// was never opened.
func ClosePostgresDB() {
	postgresMu.Lock()
	defer postgresMu.Unlock()

	if postgresDbPool != nil {
		postgresDbPool.Close()
		postgresDbPool = nil
	}
}

func getPostgresDbConnection() (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(Env.PostgresUrl)
	if err != nil {
		return nil, err
	}

	// explicit sizing: the pgx default (max(4, NumCPU)) starves a server that
	// runs several queries per request
	config.MaxConns = int32(getEnvInt("POSTGRES_MAX_CONNS", 20))
	config.MinConns = int32(getEnvInt("POSTGRES_MIN_CONNS", 2))
	config.MaxConnLifetime = time.Hour
	config.MaxConnIdleTime = 5 * time.Minute
	config.HealthCheckPeriod = time.Minute
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = map[string]string{}
	}
	config.ConnConfig.RuntimeParams["statement_timeout"] = getEnv("POSTGRES_STATEMENT_TIMEOUT", defaultStatementTimeout)

	return pgxpool.NewWithConfig(context.Background(), config)
}
