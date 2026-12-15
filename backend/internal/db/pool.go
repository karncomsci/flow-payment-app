package db

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	poolMu     sync.Mutex
	sharedPool *pgxpool.Pool
	sharedURL  string
)

// NewPool creates a configured pgxpool.Pool tuned for Neon pooled PostgreSQL and serverless scale-to-zero.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	// Avoid prepared statement cache issues behind PgBouncer / Neon transaction pooling.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.MinConns = 0
	cfg.MaxConns = 4
	cfg.MaxConnIdleTime = 30 * time.Second
	cfg.MaxConnLifetime = 5 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	return pool, nil
}

// GetOrInitPool returns a process-scoped pgxpool singleton using retryable mutex lazy-init.
func GetOrInitPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	poolMu.Lock()
	defer poolMu.Unlock()

	if sharedPool != nil && sharedURL == databaseURL {
		return sharedPool, nil
	}
	if sharedPool != nil {
		sharedPool.Close()
		sharedPool = nil
		sharedURL = ""
	}

	pool, err := NewPool(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	sharedPool = pool
	sharedURL = databaseURL
	return sharedPool, nil
}

// PingWithTimeout checks PostgreSQL connectivity within a bounded timeout (3-5s for Neon cold wake).
func PingWithTimeout(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) error {
	if pool == nil {
		return fmt.Errorf("database pool is nil")
	}
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return pool.Ping(pingCtx)
}

// CloseSharedPool closes the process-scoped pool (used on graceful local shutdown).
func CloseSharedPool() {
	poolMu.Lock()
	defer poolMu.Unlock()
	if sharedPool != nil {
		sharedPool.Close()
		sharedPool = nil
		sharedURL = ""
	}
}
