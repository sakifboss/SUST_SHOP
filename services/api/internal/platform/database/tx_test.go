package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil"
)

func TestWithTx(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewPool(t)
	name := func() string {
		var s string
		if err := pool.QueryRow(ctx, "SELECT business_name FROM store_settings").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	set := func(v string) func(pgx.Tx) error {
		return func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE store_settings SET business_name = $1", v)
			return err
		}
	}

	if err := database.WithTx(ctx, pool, set("Committed")); err != nil {
		t.Fatal(err)
	}
	if got := name(); got != "Committed" {
		t.Fatalf("commit: got %q", got)
	}

	boom := errors.New("boom")
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if err := set("RolledBack")(tx); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if got := name(); got != "Committed" {
		t.Fatalf("rollback on error: got %q", got)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic should be re-raised")
			}
		}()
		_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			_ = set("Panicked")(tx)
			panic("kaboom")
		})
	}()
	if got := name(); got != "Committed" {
		t.Fatalf("rollback on panic: got %q", got)
	}
}
