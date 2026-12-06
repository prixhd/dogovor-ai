package db

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// freshDB makes an empty database next to TEST_DATABASE_URL (its name has
// "test" in it too), runs the migrations and drops it at the end. Rollback
// tests use it: rolling back the shared test database would break the
// other packages' tests.
func freshDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	u, err := url.Parse(base)
	if err != nil || !strings.Contains(u.Path, "test") {
		t.Fatalf("TEST_DATABASE_URL must name a test database")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := fmt.Sprintf("%s_mig_%d", strings.TrimPrefix(u.Path, "/"), time.Now().UnixNano())
	if len(name) > 63 { // Postgres would cut the name, and DROP would miss it
		t.Fatalf("database name too long: %s", name)
	}
	if _, err := admin.Exec(ctx, `CREATE DATABASE "`+name+`"`); err != nil {
		t.Skipf("cannot create a database: %v", err)
	}
	// Registered before Open: a failed migration still drops the database.
	// Cleanups run last-in first-out, so the pool closes before the drop.
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DROP DATABASE IF EXISTS "`+name+`" WITH (FORCE)`)
	})
	u.Path = "/" + name
	pool, err := Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

const insertUser = `INSERT INTO users (id, email) VALUES ('00000000-0000-0000-0000-000000000001', 'a@b.test')`

func insertRequest(topic, category string) string {
	return fmt.Sprintf(`INSERT INTO lawyer_requests (id, user_id, template_slug, template_version, title, data_enc, edits_enc, complete, topic, category)
		VALUES (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', '', 0, 'т', '\x00', '\x00', true, '%s', '%s')`, topic, category)
}

// The database refuses a category the topic does not have.
func TestRequestCategoryCheck(t *testing.T) {
	pool := freshDB(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, insertUser); err != nil {
		t.Fatal(err)
	}
	for _, ok := range [][2]string{{"lawyer", "document_chat"}, {"lawyer", "court"}, {"support", "login"}, {"support", "other"}} {
		if _, err := pool.Exec(ctx, insertRequest(ok[0], ok[1])); err != nil {
			t.Errorf("%v refused: %v", ok, err)
		}
	}
	for _, bad := range [][2]string{{"support", "court"}, {"lawyer", "login"}, {"support", "document_chat"}, {"lawyer", "x"}} {
		if _, err := pool.Exec(ctx, insertRequest(bad[0], bad[1])); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// Rolling back 00018 with a signed-in user's support request stops instead
// of turning it into a lawyer request (topic would be dropped); nothing is
// deleted.
func TestDown00018KeepsSupportRequests(t *testing.T) {
	pool := freshDB(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, insertUser); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertRequest("support", "login")); err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()
	if err := goose.DownTo(sqlDB, "migrations", 17); err == nil || !strings.Contains(err.Error(), "rollback of 00018") {
		t.Fatalf("rollback: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM lawyer_requests WHERE topic = 'support'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("support request: n=%d err=%v", n, err)
	}
}

// Without support requests of signed-in users the rollback works.
func TestDown00018Clean(t *testing.T) {
	pool := freshDB(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, insertUser); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertRequest("lawyer", "document_chat")); err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()
	if err := goose.DownTo(sqlDB, "migrations", 17); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(sqlDB, "migrations"); err != nil {
		t.Fatal(err)
	}
}
