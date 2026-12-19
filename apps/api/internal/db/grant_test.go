package db_test

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dogovor-ai/api/internal/db"
	"github.com/dogovor-ai/api/internal/testutil"
)

// Audit 09.12: the API's role reads and writes rows but cannot change the
// schema or erase the audit log.
func TestGrantAppRole(t *testing.T) {
	owner := testutil.DB(t)
	ctx := context.Background()
	const role = "dogovor_test_app"
	pass := uuid.NewString()
	if err := db.EnsureRole(ctx, owner, role, pass); err != nil {
		t.Skipf("cannot create a role here: %v", err)
	}
	if err := db.EnsureRole(ctx, owner, role, pass); err != nil {
		t.Fatalf("second run (existing role): %v", err)
	}
	// As on the server (infra/ops/entry.sh): CONNECT revoked from PUBLIC, so
	// the role logs in only through GrantApp's own grant. The owner here is
	// a superuser and keeps working.
	if _, err := owner.Exec(ctx, `DO $$ BEGIN EXECUTE format('REVOKE CONNECT ON DATABASE %I FROM PUBLIC', current_database()); END $$`); err != nil {
		t.Fatal(err)
	}
	if err := db.GrantApp(ctx, owner, role); err != nil {
		t.Fatal(err)
	}
	if err := db.GrantApp(ctx, owner, `x"; DROP TABLE users; --`); err == nil {
		t.Fatal("a role name with SQL was accepted")
	}
	u, _ := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	u.User = url.UserPassword(role, pass)
	app, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	id := uuid.New()
	if _, err := app.Exec(ctx, `INSERT INTO admin_audit (id, action, target, details) VALUES ($1, 'test.grant', 'x', '{}')`, id); err != nil {
		t.Fatalf("app cannot append to the audit log: %v", err)
	}
	if _, err := app.Exec(ctx, `SELECT count(*) FROM users`); err != nil {
		t.Fatalf("app cannot read rows: %v", err)
	}
	for _, q := range []string{
		`UPDATE admin_audit SET action = 'forged' WHERE id = '` + id.String() + `'`,
		`DELETE FROM admin_audit WHERE id = '` + id.String() + `'`,
		`TRUNCATE admin_audit`,
		`DELETE FROM deletion_ledger WHERE false`,
		`INSERT INTO deletion_ledger(kind,target_id) VALUES ('users',gen_random_uuid())`,
		`CREATE TABLE app_made (id int)`,
		`DROP TABLE sessions`,
		`ALTER TABLE users ADD COLUMN x int`,
		`DELETE FROM goose_db_version`,
	} {
		if _, err := app.Exec(ctx, q); err == nil {
			t.Errorf("app was allowed: %s", q)
		}
	}
	_, _ = owner.Exec(ctx, `DELETE FROM admin_audit WHERE id = $1`, id)
}
