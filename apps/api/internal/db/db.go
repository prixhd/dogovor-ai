// Package db opens the Postgres pool and applies embedded migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open connects to Postgres and runs pending migrations.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	if err := Migrate(pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// Connect opens the pool without migrating: for the API on a server, where
// a separate one-shot step migrates as the database owner and the API
// connects as a role without DDL rights (audit 09.12).
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

var roleName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// GrantApp gives the application role exactly what the API needs: reading
// and writing rows, no DDL, and an append-only audit log (no UPDATE, DELETE
// or TRUNCATE on admin_audit), so someone who takes over the API cannot
// erase their tracks. Run by the owner after every migration, so new tables
// are covered. The role itself is created by the database init script.
func GrantApp(ctx context.Context, pool *pgxpool.Pool, role string) error {
	if !roleName.MatchString(role) {
		return fmt.Errorf("DB_APP_ROLE %q is not a plain role name", role)
	}
	r := `"` + role + `"`
	// CONNECT explicitly: a hardened database may have it revoked from
	// PUBLIC (prod-local 09.12 did), and then the role cannot even log in.
	var grantConnect string
	if err := pool.QueryRow(ctx, `SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), $1::text)`, role).Scan(&grantConnect); err != nil {
		return fmt.Errorf("grant %s: %w", role, err)
	}
	for _, q := range []string{
		grantConnect,
		`GRANT USAGE ON SCHEMA public TO ` + r,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO ` + r,
		`GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO ` + r,
		`REVOKE UPDATE, DELETE, TRUNCATE ON admin_audit FROM ` + r,
		`REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON ai_budget_reviews FROM ` + r,
		`REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON deletion_ledger FROM ` + r,
		`REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON goose_db_version FROM ` + r,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			return fmt.Errorf("grant %s: %w", role, err)
		}
	}
	return nil
}

// EnsureRole creates the application login role if it is missing and sets
// its password, so the one-shot migrate step works on new and existing
// databases alike. The values go through format(%I, %L), not concatenation.
func EnsureRole(ctx context.Context, pool *pgxpool.Pool, role, password string) error {
	if !roleName.MatchString(role) {
		return fmt.Errorf("DB_APP_ROLE %q is not a plain role name", role)
	}
	if password == "" {
		return fmt.Errorf("DB_APP_PASSWORD is empty")
	}
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists); err != nil {
		return err
	}
	verb := "ALTER"
	if !exists {
		verb = "CREATE"
	}
	var q string
	if err := pool.QueryRow(ctx, `SELECT format('`+verb+` ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', $1::text, $2::text)`, role, password).Scan(&q); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, q); err != nil {
		return fmt.Errorf("role %s: %w", role, err)
	}
	return nil
}

// migrateLock is the advisory lock key that serialises migrations.
const migrateLock = 7310195

// Migrate applies all embedded goose migrations. A Postgres advisory lock
// makes concurrent starters (several API instances, parallel test packages)
// run them one after another instead of racing on CREATE TABLE.
func Migrate(pool *pgxpool.Pool) error {
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate lock: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrateLock); err != nil {
		return fmt.Errorf("migrate lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrateLock) }()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func(d *sql.DB) { _ = d.Close() }(sqlDB)
	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.Up(sqlDB, "migrations"); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
