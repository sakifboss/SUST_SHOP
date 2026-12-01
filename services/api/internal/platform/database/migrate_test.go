package database_test

import (
	"context"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil"
)

func tableCount(t *testing.T, ctx context.Context, db database.DBTX) int {
	t.Helper()
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version'`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestMigrationsUpDownUp applies every migration, rolls all of them back, and
// applies them again, so both directions stay valid.
func TestMigrationsUpDownUp(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewEmptyPool(t)
	m, err := database.NewMigrator(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	n, err := m.Up(ctx)
	if err != nil {
		t.Fatalf("up: %v", err)
	}
	if n == 0 {
		t.Fatal("expected at least one migration to run")
	}
	if got := tableCount(t, ctx, pool); got != 12 {
		t.Fatalf("after up: %d tables, want 12", got)
	}
	var business string
	if err := pool.QueryRow(ctx, "SELECT business_name FROM store_settings WHERE id = 1").Scan(&business); err != nil {
		t.Fatalf("settings row: %v", err)
	}

	for i := 0; i < n; i++ {
		if err := m.Down(ctx); err != nil {
			t.Fatalf("down #%d: %v", i+1, err)
		}
	}
	if got := tableCount(t, ctx, pool); got != 0 {
		t.Fatalf("after down: %d tables, want 0", got)
	}

	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if got := tableCount(t, ctx, pool); got != 12 {
		t.Fatalf("after second up: %d tables, want 12", got)
	}
}
