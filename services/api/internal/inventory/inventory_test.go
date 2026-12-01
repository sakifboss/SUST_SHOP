package inventory_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

func setup(t *testing.T) (*apptest.App, *apptest.Client, int64, int64) {
	t.Helper()
	app := apptest.New(t)
	c := app.Admin()
	cat := c.Post("/api/v1/admin/categories", map[string]any{"name": "Grocery"}).Expect(http.StatusCreated).Data()
	mk := func(name string, stock int) int64 {
		p := c.Post("/api/v1/admin/products", map[string]any{"category_id": cat["id"], "name": name, "regular_price_paisa": 1000, "stock_quantity": stock}).
			Expect(http.StatusCreated).Data()
		return int64(p["id"].(float64))
	}
	return app, c, mk("Rice", 10), mk("Oil", 2)
}

func stock(app *apptest.App, id int64) int64 {
	return app.QueryInt(`SELECT stock_quantity FROM products WHERE id = $1`, id)
}

func newOrder(t *testing.T, app *apptest.App, number string, items map[int64]int) int64 {
	t.Helper()
	orderID := app.QueryInt(`INSERT INTO orders (order_number, tracking_token_hash, payment_method, customer_name, customer_phone,
		shipping_address, district, subtotal_paisa, delivery_charge_paisa, total_paisa, payment_due_at)
		VALUES ($1, decode(md5($1), 'hex'), 'BKASH', 'Test', '01712345678', 'Somewhere 123', 'Dhaka', 0, 0, 0, now() + interval '1 day')
		RETURNING id`, number)
	for pid, q := range items {
		app.Exec(`INSERT INTO order_items (order_id, product_id, product_name, product_slug, unit_price_paisa, regular_unit_price_paisa, quantity, line_total_paisa)
			VALUES ($1, $2, 'x', 'x', 1000, 1000, $3, $3 * 1000)`, orderID, pid, q)
	}
	return orderID
}

func TestManualAdjustment(t *testing.T) {
	app, c, rice, _ := setup(t)
	path := fmt.Sprintf("/api/v1/admin/products/%d/stock-adjustments", rice)

	res := c.Post(path, map[string]any{"quantity_change": 5, "note": "New delivery"}).Expect(http.StatusCreated).Data()
	if res["stock_quantity"].(float64) != 15 {
		t.Fatalf("after +5: %v", res)
	}
	mv := res["movement"].(map[string]any)
	if mv["movement_type"] != "MANUAL_ADJUSTMENT" || mv["stock_after"].(float64) != 15 || mv["note"] != "New delivery" || mv["admin_name"] != "Test Admin" {
		t.Fatalf("movement: %v", mv)
	}
	c.Post(path, map[string]any{"quantity_change": -15, "note": "Damaged"}).Expect(http.StatusCreated)
	if stock(app, rice) != 0 {
		t.Fatal("expected 0")
	}

	// Negative result → 422 and nothing changes.
	neg := c.Post(path, map[string]any{"quantity_change": -1, "note": "x"}).Expect(http.StatusUnprocessableEntity)
	if neg.ErrorCode() != "STOCK_WOULD_BE_NEGATIVE" || stock(app, rice) != 0 {
		t.Fatalf("negative: %s", neg.Body)
	}
	// Zero change and a missing note are invalid.
	f := c.Post(path, map[string]any{"quantity_change": 0, "note": ""}).Expect(http.StatusUnprocessableEntity).ErrorFields()
	if f["quantity_change"] == nil || f["note"] != "required" {
		t.Fatalf("fields: %v", f)
	}
	c.Post("/api/v1/admin/products/999999/stock-adjustments", map[string]any{"quantity_change": 1, "note": "x"}).Expect(http.StatusNotFound)

	hist := c.Get(fmt.Sprintf("/api/v1/admin/products/%d/stock-movements", rice)).Expect(http.StatusOK)
	list := hist.List()
	if len(list) != 3 || list[0]["quantity_change"].(float64) != -15 || list[2]["movement_type"] != "INITIAL_STOCK" {
		t.Fatalf("history: %v", list)
	}
	if n := app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'stock.adjust'`); n != 2 {
		t.Fatalf("audit = %d", n)
	}
}

func TestLowStockList(t *testing.T) {
	app, c, rice, oil := setup(t)
	_ = app
	list := c.Get("/api/v1/admin/inventory/low-stock").Expect(http.StatusOK).List()
	if len(list) != 1 || int64(list[0]["id"].(float64)) != oil {
		t.Fatalf("low stock: %v", list)
	}
	c.Post(fmt.Sprintf("/api/v1/admin/products/%d/stock-adjustments", rice), map[string]any{"quantity_change": -8, "note": "sold offline"}).
		Expect(http.StatusCreated)
	if n := len(c.Get("/api/v1/admin/inventory/low-stock").List()); n != 2 {
		t.Fatalf("low stock count = %d", n)
	}
}

func TestReserveForOrder(t *testing.T) {
	app, _, rice, oil := setup(t)
	ctx := context.Background()
	order := newOrder(t, app, "ORD-A", map[int64]int{rice: 3, oil: 5})

	// Oil has 2 < 5: nothing changes and the shortage is reported.
	err := database.WithTx(ctx, app.Pool, func(tx pgx.Tx) error {
		return inventory.ReserveForOrder(ctx, tx, order, []inventory.Line{{ProductID: oil, Quantity: 5}, {ProductID: rice, Quantity: 3}})
	})
	var short *inventory.InsufficientStockError
	if !errors.As(err, &short) || len(short.Shortages) != 1 || short.Shortages[0] != (inventory.Shortage{ProductID: oil, Requested: 5, Available: 2}) {
		t.Fatalf("err = %v", err)
	}
	if stock(app, rice) != 10 || stock(app, oil) != 2 {
		t.Fatal("stock must be unchanged after a failed reservation")
	}
	if he := short.HTTPError(); he.Status != http.StatusConflict || he.Code != "INSUFFICIENT_STOCK" {
		t.Fatalf("http error: %+v", he)
	}

	// Duplicate lines are merged: 1 + 2 = 3 rice.
	err = database.WithTx(ctx, app.Pool, func(tx pgx.Tx) error {
		return inventory.ReserveForOrder(ctx, tx, order, []inventory.Line{{ProductID: rice, Quantity: 1}, {ProductID: oil, Quantity: 2}, {ProductID: rice, Quantity: 2}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if stock(app, rice) != 7 || stock(app, oil) != 0 {
		t.Fatalf("stock after reserve: rice=%d oil=%d", stock(app, rice), stock(app, oil))
	}
	if n := app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE order_id = $1 AND movement_type = 'ORDER_RESERVED'`, order); n != 2 {
		t.Fatalf("reserved movements = %d", n)
	}
	// Archived products cannot be reserved.
	app.Exec(`UPDATE products SET deleted_at = now() WHERE id = $1`, rice)
	order2 := newOrder(t, app, "ORD-B", map[int64]int{rice: 1})
	err = database.WithTx(ctx, app.Pool, func(tx pgx.Tx) error {
		return inventory.ReserveForOrder(ctx, tx, order2, []inventory.Line{{ProductID: rice, Quantity: 1}})
	})
	if _, ok := inventory.IsInsufficientStock(err); !ok {
		t.Fatalf("archived product reserve err = %v", err)
	}
}

func TestReleaseForOrderOnlyOnce(t *testing.T) {
	app, _, rice, oil := setup(t)
	ctx := context.Background()
	order := newOrder(t, app, "ORD-R", map[int64]int{rice: 4, oil: 1})
	if err := database.WithTx(ctx, app.Pool, func(tx pgx.Tx) error {
		return inventory.ReserveForOrder(ctx, tx, order, []inventory.Line{{ProductID: rice, Quantity: 4}, {ProductID: oil, Quantity: 1}})
	}); err != nil {
		t.Fatal(err)
	}
	if stock(app, rice) != 6 || stock(app, oil) != 1 {
		t.Fatal("reserve failed")
	}

	release := func() bool {
		var released bool
		if err := database.WithTx(ctx, app.Pool, func(tx pgx.Tx) error {
			var err error
			released, err = inventory.ReleaseForOrder(ctx, tx, order)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return released
	}
	if !release() {
		t.Fatal("first release should apply")
	}
	if release() {
		t.Fatal("second release must be a no-op")
	}
	if stock(app, rice) != 10 || stock(app, oil) != 2 {
		t.Fatalf("stock restored more or less than once: rice=%d oil=%d", stock(app, rice), stock(app, oil))
	}
	if n := app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE order_id = $1 AND movement_type = 'ORDER_RELEASED'`, order); n != 2 {
		t.Fatalf("released movements = %d", n)
	}
	if n := app.QueryInt(`SELECT count(*) FROM orders WHERE id = $1 AND stock_released_at IS NOT NULL`, order); n != 1 {
		t.Fatal("stock_released_at not set")
	}
}

func TestMergeLines(t *testing.T) {
	got := inventory.MergeLines([]inventory.Line{{ProductID: 9, Quantity: 1}, {ProductID: 2, Quantity: 2}, {ProductID: 9, Quantity: 3}})
	if len(got) != 2 || got[0] != (inventory.Line{ProductID: 2, Quantity: 2}) || got[1] != (inventory.Line{ProductID: 9, Quantity: 4}) {
		t.Fatalf("got %v", got)
	}
}
