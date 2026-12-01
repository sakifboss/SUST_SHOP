// Package testutil provides real-PostgreSQL databases for tests.
//
// TEST_DATABASE_URL points at an existing "maintenance" database. A template
// database with all migrations applied is built once per schema version; every
// test then gets its own throw-away clone (CREATE DATABASE ... TEMPLATE), so
// tests can commit, run concurrently, and never see each other's data.
package testutil

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/migrations"
)

const lockID = 727_401_001 // arbitrary advisory lock id for template creation

// MaintenanceURL returns TEST_DATABASE_URL or fails the test.
func MaintenanceURL(t testing.TB) string {
	t.Helper()
	u := os.Getenv("TEST_DATABASE_URL")
	if u == "" {
		t.Fatal("TEST_DATABASE_URL is not set; start postgres (make db) and export TEST_DATABASE_URL, or run `make test-api`")
	}
	return u
}

// NewPool returns a pool on a fresh, fully migrated database that is dropped when the test ends.
func NewPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	base := MaintenanceURL(t)
	tpl := ensureTemplate(t, base)
	name := "bdshop_t_" + randomSuffix()
	adminExec(t, base, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", pgx.Identifier{name}.Sanitize(), pgx.Identifier{tpl}.Sanitize()))
	return openAndCleanup(ctx, t, base, name)
}

// NewEmptyPool returns a pool on a fresh, empty database (no migrations).
func NewEmptyPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	base := MaintenanceURL(t)
	name := "bdshop_e_" + randomSuffix()
	adminExec(t, base, fmt.Sprintf("CREATE DATABASE %s", pgx.Identifier{name}.Sanitize()))
	return openAndCleanup(context.Background(), t, base, name)
}

// URLFor returns base with the database name replaced.
func URLFor(t testing.TB, base, dbName string) string {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + dbName
	return u.String()
}

func openAndCleanup(ctx context.Context, t testing.TB, base, name string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(URLFor(t, base, name))
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		adminExec(t, base, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", pgx.Identifier{name}.Sanitize()))
	})
	return pool
}

func adminExec(t testing.TB, base, sql string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func ensureTemplate(t testing.TB, base string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	name := "bdshop_tpl_" + schemaHash(t)

	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	defer conn.Close(context.Background())

	// Serialize template creation across parallel `go test` package processes.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", lockID) //nolint:errcheck

	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		return name
	}

	// Drop stale templates from older schema versions.
	rows, err := conn.Query(ctx, "SELECT datname FROM pg_database WHERE datname LIKE 'bdshop\\_tpl\\_%'")
	if err != nil {
		t.Fatal(err)
	}
	stale, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stale {
		_, _ = conn.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", pgx.Identifier{s}.Sanitize()))
	}

	building := name + "_build"
	_, _ = conn.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", pgx.Identifier{building}.Sanitize()))
	if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", pgx.Identifier{building}.Sanitize())); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, URLFor(t, base, building))
	if err != nil {
		t.Fatal(err)
	}
	m, err := database.NewMigrator(pool)
	if err != nil {
		pool.Close()
		t.Fatal(err)
	}
	_, err = m.Up(ctx)
	_ = m.Close()
	pool.Close()
	if err != nil {
		t.Fatalf("migrate template: %v", err)
	}
	if _, err := conn.Exec(ctx, fmt.Sprintf("ALTER DATABASE %s RENAME TO %s", pgx.Identifier{building}.Sanitize(), pgx.Identifier{name}.Sanitize())); err != nil {
		t.Fatal(err)
	}
	return name
}

func schemaHash(t testing.TB) string {
	t.Helper()
	h := sha256.New()
	var names []string
	err := fs.WalkDir(migrations.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, n := range names {
		b, err := fs.ReadFile(migrations.FS, n)
		if err != nil {
			t.Fatal(err)
		}
		h.Write([]byte(n))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func randomSuffix() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
