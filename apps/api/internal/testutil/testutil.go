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
