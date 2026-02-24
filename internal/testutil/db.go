// Package testutil provides shared test utilities including database connection
// and transaction-based test isolation.
//
// Tests use testcontainers-go to spin up ephemeral Postgres and Redis containers
// automatically. No docker-compose or external setup is required -- just run
// `make test` or `go test ./...`.
package testutil

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
)

// TestDAO wraps a transaction and implements db.TxRunner.
// Uses savepoints for nested WithTransaction calls.
type TestDAO struct {
	t              testing.TB
	tx             pgx.Tx
	Queries        *db.Queries
	savepointCount int
}

// WithTransaction creates a savepoint instead of a real transaction.
func (d *TestDAO) WithTransaction(ctx context.Context, fn func(ctx context.Context, qtx *db.Queries) error) error {
	d.savepointCount++
	sp := fmt.Sprintf("sp_%d", d.savepointCount)

	if _, err := d.tx.Exec(ctx, "SAVEPOINT "+sp); err != nil {
		return fmt.Errorf("failed to create savepoint: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			if _, rbErr := d.tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+sp); rbErr != nil {
				d.t.Logf("failed to rollback savepoint %s during panic recovery: %v", sp, rbErr)
			}
			panic(p)
		}
	}()

	if err := fn(ctx, d.Queries.WithTx(d.tx)); err != nil {
		if _, rbErr := d.tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+sp); rbErr != nil {
			d.t.Logf("failed to rollback savepoint %s: %v", sp, rbErr)
		}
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

	pool, err := startPostgresContainer()
	if err != nil {
		t.Fatalf("failed to get test pool: %v", err)
	}

	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("failed to begin transaction: %v", err)
	}

	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Logf("failed to rollback test transaction: %v", err)
		}
	})

	return &TestDAO{t: t, tx: tx, Queries: db.New(tx)}
}
