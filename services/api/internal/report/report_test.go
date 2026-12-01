package report_test

import (
	"net/http"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

// insertOrder creates an order row directly with a given status, totals and UTC creation time.
func insertOrder(app *apptest.App, num, status string, subtotal, delivery int64, createdUTC string, productID int64, qty int) {
	id := app.QueryInt(`INSERT INTO orders (order_number, tracking_token_hash, status, payment_method, customer_name, customer_phone,
		shipping_address, district, subtotal_paisa, delivery_charge_paisa, total_paisa, payment_due_at, created_at)
		VALUES ($1, decode(md5($1), 'hex'), $2, 'BKASH', 'Test', '01712345678', 'Somewhere 123', 'Dhaka', $3::bigint, $4::bigint, $3::bigint + $4::bigint, now(), $5::timestamptz)
		RETURNING id`, num, status, subtotal, delivery, createdUTC)
	app.Exec(`INSERT INTO order_items (order_id, product_id, product_name, product_slug, unit_price_paisa, regular_unit_price_paisa, quantity, line_total_paisa)
		VALUES ($1, $2, 'Snapshot name', 'x', $3::bigint / $4::int, $3::bigint / $4::int, $4::int, $3::bigint)`, id, productID, subtotal, qty)
}

func setup(t *testing.T) (*apptest.App, *apptest.Client, int64, int64) {
	t.Helper()
	app := apptest.New(t)
	c := app.Admin()
	cat := c.Post("/api/v1/admin/categories", map[string]any{"name": "Grocery"}).Expect(http.StatusCreated).Data()
	mk := func(name string, stock int) int64 {
		return int64(c.Post("/api/v1/admin/products", map[string]any{"category_id": cat["id"], "name": name, "regular_price_paisa": 1000, "stock_quantity": stock}).
			Expect(http.StatusCreated).Data()["id"].(float64))
	}
	return app, c, mk("Rice", 50), mk("Oil", 2)
}

func TestDashboardStatsDefinitions(t *testing.T) {
	app, c, rice, oil := setup(t)
	// Sales statuses: VERIFIED, CONFIRMED, PROCESSING, SHIPPED, DELIVERED.
	insertOrder(app, "O1", "DELIVERED", 10000, 6000, "2026-11-01T10:00:00Z", rice, 10)
	insertOrder(app, "O2", "CONFIRMED", 20000, 12000, "2026-11-02T10:00:00Z", rice, 20)
	insertOrder(app, "O3", "PAYMENT_VERIFIED", 5000, 6000, "2026-11-03T10:00:00Z", oil, 5)
	// Not sales.
	insertOrder(app, "O4", "PENDING_PAYMENT", 7000, 6000, "2026-11-04T10:00:00Z", rice, 7)
	insertOrder(app, "O5", "PAYMENT_SUBMITTED", 8000, 6000, "2026-11-05T10:00:00Z", rice, 8)
	insertOrder(app, "O6", "CANCELLED", 9000, 6000, "2026-11-06T10:00:00Z", rice, 9)
	insertOrder(app, "O7", "PAYMENT_REJECTED", 9000, 6000, "2026-11-07T10:00:00Z", rice, 9)
	app.Exec(`INSERT INTO payments (order_id, method, transaction_id, sender_phone, amount_paisa)
		SELECT id, 'BKASH', 'TRX000001', '01912345678', total_paisa FROM orders WHERE order_number = 'O5'`)

	st := c.Get("/api/v1/admin/dashboard/stats").Expect(http.StatusOK).Data()
	want := map[string]float64{
		"total_orders":                  7,
		"total_sales_paisa":             16000 + 32000 + 11000, // totals incl. delivery
		"revenue_paisa":                 10000 + 20000 + 5000,  // subtotals only
		"pending_orders":                4,                     // O2 confirmed, O3 verified, O4, O5
		"pending_payment_verifications": 1,
		"completed_orders":              1,
		"total_products":                2,
		"low_stock_products":            1, // oil: 2 <= 5
	}
	for k, v := range want {
		if st[k].(float64) != v {
			t.Errorf("%s = %v, want %v", k, st[k], v)
		}
	}
	app.Client().Get("/api/v1/admin/dashboard/stats").Expect(http.StatusUnauthorized)
}

func TestSalesReportDhakaBuckets(t *testing.T) {
	app, c, rice, _ := setup(t)
	// Dhaka is UTC+6. 2026-11-30T17:59:59Z = Nov 30 23:59:59 Dhaka; 18:00:00Z = Dec 1 00:00 Dhaka.
	insertOrder(app, "A", "DELIVERED", 10000, 6000, "2026-11-30T17:59:59Z", rice, 1)
	insertOrder(app, "B", "DELIVERED", 20000, 6000, "2026-11-30T18:00:00Z", rice, 2)
	insertOrder(app, "C", "SHIPPED", 30000, 12000, "2026-12-02T03:00:00Z", rice, 3)
	insertOrder(app, "D", "CANCELLED", 99900, 6000, "2026-12-01T05:00:00Z", rice, 9) // not a sale

	r := c.Get("/api/v1/admin/reports/sales?period=day&from=2026-11-30&to=2026-12-03").Expect(http.StatusOK).Data()
	b := r["buckets"].([]any)
	if len(b) != 4 {
		t.Fatalf("buckets = %d (zero-filled 4 days expected)", len(b))
	}
	expect := []struct {
		day    string
		orders float64
		sales  float64
	}{{"2026-11-30", 1, 16000}, {"2026-12-01", 1, 26000}, {"2026-12-02", 1, 42000}, {"2026-12-03", 0, 0}}
	for i, e := range expect {
		got := b[i].(map[string]any)
		if got["period_start"] != e.day || got["orders"].(float64) != e.orders || got["sales_paisa"].(float64) != e.sales {
			t.Errorf("bucket %d = %v, want %+v", i, got, e)
		}
	}
	if r["total_orders"].(float64) != 3 || r["total_revenue_paisa"].(float64) != 60000 {
		t.Fatalf("totals: %v", r)
	}

	// Month buckets.
	m := c.Get("/api/v1/admin/reports/sales?period=month&from=2026-11-01&to=2026-12-31").Expect(http.StatusOK).Data()
	mb := m["buckets"].([]any)
	if len(mb) != 2 || mb[0].(map[string]any)["orders"].(float64) != 1 || mb[1].(map[string]any)["orders"].(float64) != 2 {
		t.Fatalf("months: %v", mb)
	}
	// Week buckets start on Monday (2026-11-30 is a Monday).
	w := c.Get("/api/v1/admin/reports/sales?period=week&from=2026-11-30&to=2026-12-06").Expect(http.StatusOK).Data()
	wb := w["buckets"].([]any)
	if len(wb) != 1 || wb[0].(map[string]any)["period_start"] != "2026-11-30" || wb[0].(map[string]any)["orders"].(float64) != 3 {
		t.Fatalf("weeks: %v", wb)
	}
	// Validation.
	c.Get("/api/v1/admin/reports/sales?period=year").Expect(http.StatusUnprocessableEntity)
	c.Get("/api/v1/admin/reports/sales?from=2026-12-05&to=2026-12-01").Expect(http.StatusUnprocessableEntity)
	c.Get("/api/v1/admin/reports/sales?from=2020-01-01&to=2026-12-01").Expect(http.StatusUnprocessableEntity)
	// Defaults: last 30 days.
	if n := len(c.Get("/api/v1/admin/reports/sales").Expect(http.StatusOK).Data()["buckets"].([]any)); n != 30 {
		t.Fatalf("default buckets = %d", n)
	}
}

func TestTopProducts(t *testing.T) {
	app, c, rice, oil := setup(t)
	insertOrder(app, "A", "DELIVERED", 10000, 6000, "2026-12-01T06:00:00Z", rice, 5)
	insertOrder(app, "B", "CONFIRMED", 3000, 6000, "2026-12-01T07:00:00Z", oil, 3)
	insertOrder(app, "C", "DELIVERED", 2000, 6000, "2026-12-01T08:00:00Z", oil, 4)
	insertOrder(app, "D", "PENDING_PAYMENT", 99000, 6000, "2026-12-01T09:00:00Z", rice, 99)
	list := c.Get("/api/v1/admin/reports/top-products?from=2026-12-01&to=2026-12-01").Expect(http.StatusOK).List()
	if len(list) != 2 || int64(list[0]["product_id"].(float64)) != oil || list[0]["quantity_sold"].(float64) != 7 ||
		list[0]["orders"].(float64) != 2 || list[0]["name"] != "Oil" || list[1]["quantity_sold"].(float64) != 5 {
		t.Fatalf("top: %v", list)
	}
	if n := len(c.Get("/api/v1/admin/reports/top-products?from=2026-12-01&to=2026-12-01&limit=1").List()); n != 1 {
		t.Fatal("limit")
	}
	c.Get("/api/v1/admin/reports/top-products?limit=500").Expect(http.StatusUnprocessableEntity)
}
