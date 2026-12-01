package order_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

type fixture struct {
	app                                *apptest.App
	admin                              *apptest.Client
	rice, oil, empty, inactive, hidden int64
}

func setup(t *testing.T) *fixture {
	t.Helper()
	app := apptest.New(t)
	c := app.Admin()
	cat := c.Post("/api/v1/admin/categories", map[string]any{"name": "Grocery"}).Expect(http.StatusCreated).Data()
	hiddenCat := c.Post("/api/v1/admin/categories", map[string]any{"name": "Hidden", "is_active": false}).Expect(http.StatusCreated).Data()
	mk := func(catID any, name string, regular int, sale any, stock int, active bool) int64 {
		body := map[string]any{"category_id": catID, "name": name, "regular_price_paisa": regular, "stock_quantity": stock, "is_active": active}
		if sale != nil {
			body["sale_price_paisa"] = sale
		}
		return int64(c.Post("/api/v1/admin/products", body).Expect(http.StatusCreated).Data()["id"].(float64))
	}
	f := &fixture{app: app, admin: c}
	f.rice = mk(cat["id"], "Rice", 45000, 42000, 10, true)
	f.oil = mk(cat["id"], "Oil", 19000, nil, 2, true)
	f.empty = mk(cat["id"], "Empty", 1000, nil, 0, true)
	f.inactive = mk(cat["id"], "Inactive", 1000, nil, 5, false)
	f.hidden = mk(hiddenCat["id"], "In hidden category", 1000, nil, 5, true)
	c.Put("/api/v1/admin/settings", map[string]any{
		"business_name": "Shop", "delivery_charge_inside_dhaka_paisa": 6000, "delivery_charge_outside_dhaka_paisa": 12000,
		"payment_window_hours": 24, "store_open": true,
		"bkash_enabled": true, "bkash_number": "01812345678", "bkash_account_type": "PERSONAL",
		"payment_instructions": "Send Money with your order number as reference.",
	}).Expect(http.StatusOK)
	return f
}

func items(m map[int64]int) []map[string]any {
	var out []map[string]any
	for id, q := range m {
		out = append(out, map[string]any{"product_id": id, "quantity": q})
	}
	return out
}

func TestQuotePricesFromDatabase(t *testing.T) {
	f := setup(t)
	pub := f.app.Client()

	q := pub.Post("/api/v1/checkout/quote", map[string]any{
		"items":    []map[string]any{{"product_id": f.rice, "quantity": 2}, {"product_id": f.oil, "quantity": 1}, {"product_id": f.rice, "quantity": 1}},
		"district": "Dhaka",
	}).Expect(http.StatusOK).Data()

	// Rice: sale 420.00 x 3 (duplicates merged) = 1260.00; oil 190.00 → subtotal 1450.00; Dhaka delivery 60.00.
	if q["subtotal_paisa"].(float64) != 145000 || q["delivery_charge_paisa"].(float64) != 6000 || q["total_paisa"].(float64) != 151000 {
		t.Fatalf("totals: %v", q)
	}
	if q["has_problems"] != false || q["store_open"] != true {
		t.Fatalf("flags: %v", q)
	}
	lines := q["items"].([]any)
	if len(lines) != 2 {
		t.Fatalf("lines = %d (duplicates must merge)", len(lines))
	}
	rice := lines[0].(map[string]any)
	if rice["unit_price_paisa"].(float64) != 42000 || rice["regular_unit_price_paisa"].(float64) != 45000 || rice["quantity"].(float64) != 3 || rice["line_total_paisa"].(float64) != 126000 {
		t.Fatalf("rice line: %v", rice)
	}

	// Outside Dhaka uses the other rate; no district → no delivery/total.
	q = pub.Post("/api/v1/checkout/quote", map[string]any{"items": items(map[int64]int{f.oil: 1}), "district": "Sylhet"}).Expect(http.StatusOK).Data()
	if q["delivery_charge_paisa"].(float64) != 12000 || q["total_paisa"].(float64) != 31000 {
		t.Fatalf("outside Dhaka: %v", q)
	}
	q = pub.Post("/api/v1/checkout/quote", map[string]any{"items": items(map[int64]int{f.oil: 1})}).Expect(http.StatusOK).Data()
	if q["delivery_charge_paisa"] != nil || q["total_paisa"] != nil || q["subtotal_paisa"].(float64) != 19000 {
		t.Fatalf("no district: %v", q)
	}

	// The client cannot send prices: unknown fields are rejected outright.
	pub.Post("/api/v1/checkout/quote", `{"items":[{"product_id":1,"quantity":1,"unit_price_paisa":1}]}`).Expect(http.StatusBadRequest)
	pub.Post("/api/v1/checkout/quote", `{"items":[{"product_id":1,"quantity":1}],"total_paisa":1}`).Expect(http.StatusBadRequest)

	// Nothing is saved.
	if n := f.app.QueryInt(`SELECT count(*) FROM orders`); n != 0 {
		t.Fatal("quote must not create orders")
	}
	if n := f.app.QueryInt(`SELECT stock_quantity FROM products WHERE id = $1`, f.rice); n != 10 {
		t.Fatal("quote must not change stock")
	}
}

func TestQuoteProblems(t *testing.T) {
	f := setup(t)
	q := f.app.Client().Post("/api/v1/checkout/quote", map[string]any{
		"items": []map[string]any{
			{"product_id": f.rice, "quantity": 1},
			{"product_id": f.oil, "quantity": 5},
			{"product_id": f.empty, "quantity": 1},
			{"product_id": f.inactive, "quantity": 1},
			{"product_id": f.hidden, "quantity": 1},
			{"product_id": 999999, "quantity": 1},
		},
		"district": "Dhaka",
	}).Expect(http.StatusOK).Data()

	if q["has_problems"] != true {
		t.Fatal("has_problems should be true")
	}
	byID := map[int64]map[string]any{}
	for _, it := range q["items"].([]any) {
		m := it.(map[string]any)
		byID[int64(m["product_id"].(float64))] = m
	}
	want := map[int64]any{f.rice: nil, f.oil: "INSUFFICIENT_STOCK", f.empty: "OUT_OF_STOCK", f.inactive: "UNAVAILABLE", f.hidden: "UNAVAILABLE", 999999: "UNAVAILABLE"}
	for id, problem := range want {
		if got := byID[id]["problem"]; got != problem {
			t.Errorf("product %d problem = %v, want %v", id, got, problem)
		}
	}
	if byID[f.oil]["available_quantity"].(float64) != 2 {
		t.Fatal("available_quantity for insufficient stock")
	}
	if _, has := byID[f.empty]["available_quantity"]; has {
		t.Fatal("available_quantity only for INSUFFICIENT_STOCK")
	}
	if byID[999999]["name"] != nil {
		t.Fatal("unknown product has no name")
	}
	// Subtotal only counts orderable lines (rice 420.00).
	if q["subtotal_paisa"].(float64) != 42000 {
		t.Fatalf("subtotal = %v", q["subtotal_paisa"])
	}
	// Archived products are unavailable too.
	f.admin.Delete(fmt.Sprintf("/api/v1/admin/products/%d", f.rice)).Expect(http.StatusNoContent)
	q = f.app.Client().Post("/api/v1/checkout/quote", map[string]any{"items": items(map[int64]int{f.rice: 1})}).Expect(http.StatusOK).Data()
	if q["items"].([]any)[0].(map[string]any)["problem"] != "UNAVAILABLE" {
		t.Fatal("archived product must be unavailable")
	}
}

func TestQuoteValidation(t *testing.T) {
	f := setup(t)
	pub := f.app.Client()
	cases := []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"items": []map[string]any{}}, "items"},
		{map[string]any{"items": items(map[int64]int{f.rice: 0})}, "items[0].quantity"},
		{map[string]any{"items": items(map[int64]int{f.rice: 101})}, "items[0].quantity"},
		{map[string]any{"items": []map[string]any{{"product_id": f.rice, "quantity": 60}, {"product_id": f.rice, "quantity": 60}}}, "items[0].quantity"},
		{map[string]any{"items": items(map[int64]int{0: 1})}, "items[0].product_id"},
		{map[string]any{"items": items(map[int64]int{f.rice: 1}), "district": "Gotham"}, "district"},
	}
	for i, tc := range cases {
		res := pub.Post("/api/v1/checkout/quote", tc.body).Expect(http.StatusUnprocessableEntity)
		if res.ErrorFields()[tc.field] == nil {
			t.Errorf("case %d: expected field error on %s, got %s", i, tc.field, res.Body)
		}
	}
	var many []map[string]any
	for i := 1; i <= 51; i++ {
		many = append(many, map[string]any{"product_id": i, "quantity": 1})
	}
	if pub.Post("/api/v1/checkout/quote", map[string]any{"items": many}).Expect(http.StatusUnprocessableEntity).ErrorFields()["items"] != "too_many" {
		t.Fatal("51 items must be rejected")
	}
}
