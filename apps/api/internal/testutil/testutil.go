// Package testutil provides a migrated Postgres pool for integration tests.
package testutil

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dogovor-ai/api/internal/db"
	"github.com/dogovor-ai/api/internal/seal"
)

// checkTestURL refuses any database that is not clearly a test one: the
// tests create and delete rows, so they must never run against the app's
// database (on a server with production settings that would be production).
func checkTestURL(testURL, appURL string) error {
	u, err := url.Parse(testURL)
	if err != nil || u.Host == "" {
		return errors.New("TEST_DATABASE_URL is not a valid postgres URL")
	}
	if !strings.Contains(strings.ToLower(strings.TrimPrefix(u.Path, "/")), "test") {
		return errors.New("TEST_DATABASE_URL must point to a database whose name contains «test» (e.g. dogovor_test)")
	}
	if appURL != "" && testURL == appURL {
		return errors.New("TEST_DATABASE_URL must differ from DATABASE_URL")
	}
	return nil
}

// DB returns a pool to TEST_DATABASE_URL or skips the test when unset.
func DB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	if err := checkTestURL(dsn, os.Getenv("DATABASE_URL")); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// testDataKey is a fixed DATA_KEY for tests only.
const testDataKey = "dGVzdC1vbmx5LWRhdGEta2V5LWZvci10ZXN0cy0zMiE="

// DataBox is the cipher for user data in tests.
func DataBox(t *testing.T) *seal.Box {
	t.Helper()
	m, err := seal.MasterKey("DATA_KEY", testDataKey)
	if err != nil {
		t.Fatal(err)
	}
	b, err := seal.New(m, seal.PurposeUserData)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// LockDutyRates holds a lock on the shared duty_rates row for the rest of
// the test: the store and server packages run at the same time against
// one test database, and tests that change the row take it in turn.
func LockDutyRates(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	conn, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_lock(7302001)`); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(7302001)`)
		conn.Release()
	})
}
