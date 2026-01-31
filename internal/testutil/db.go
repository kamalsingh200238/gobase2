// Package testutil provides shared test utilities including database connection
// and transaction-based test isolation.
//
// Tests connect to the dev database (docker-compose) and use transactions with
// automatic rollback, so no data pollution occurs.
//
// Prerequisites:
//   - Run `docker compose up -d` before running tests
//   - DATABASE_URL env var must be set (or uses default localhost:5433)
package testutil

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kamalsingh200238/gobase/db"
)

// getTestDatabaseURL returns the database URL for testing.
func getTestDatabaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return url
	}
	// Default: local docker-compose database
	return "postgresql://gobase:password@localhost:5433/gobase?sslmode=disable"
}

// getTestPool returns a shared connection pool for tests.
// The pool is created once and reused across all tests.
// Uses sync.OnceValues to ensure thread-safe single initialization.
var getTestPool = sync.OnceValues(func() (*pgxpool.Pool, error) {
	ctx := context.Background()
	connStr := getTestDatabaseURL()

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to create test pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database (is docker-compose running?): %w", err)
	}

	return pool, nil
})

// TestDAO wraps a transaction and implements db.TxRunner.
// Uses savepoints for nested WithTransaction calls.
type TestDAO struct {
	tx             pgx.Tx
	Queries        *db.Queries
	savepointCount int
}

// WithTransaction creates a savepoint instead of a real transaction.
func (d *TestDAO) WithTransaction(ctx context.Context, fn func(qtx *db.Queries) error) error {
	d.savepointCount++
	sp := fmt.Sprintf("sp_%d", d.savepointCount)

	if _, err := d.tx.Exec(ctx, "SAVEPOINT "+sp); err != nil {
		return fmt.Errorf("failed to create savepoint: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_, _ = d.tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+sp)
			panic(p)
		}
	}()

	if err := fn(d.Queries.WithTx(d.tx)); err != nil {
		_, _ = d.tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+sp)
		return err
	}

	if _, err := d.tx.Exec(ctx, "RELEASE SAVEPOINT "+sp); err != nil {
		return fmt.Errorf("failed to release savepoint: %w", err)
	}
	return nil
}

// SetupTestTx creates a TestDAO with a transaction that rolls back on test cleanup.
func SetupTestTx(t *testing.T) *TestDAO {
	t.Helper()

	pool, err := getTestPool()
	if err != nil {
		t.Fatalf("failed to get test pool: %v", err)
	}

	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	t.Cleanup(func() {
		_ = tx.Rollback(ctx)
	})

	return &TestDAO{tx: tx, Queries: db.New(tx)}
}
