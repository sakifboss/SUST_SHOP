package order_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

func orderBody(items map[int64]int, district string) map[string]any {
	return map[string]any{
		"items":            items2(items),
		"customer_name":    "  Rahim   Uddin ",
		"customer_phone":   "+880 1712-345678",
		"shipping_address": "House 10, Road 3, Mirpur",
		"district":         district,
		"area":             "Mirpur 10",
		"payment_method":   "BKASH",
	}
}

func items2(m map[int64]int) []map[string]any {
	out := []map[string]any{}
	for id, q := range m {
		out = append(out, map[string]any{"product_id": id, "quantity": q})
	}
	return out
}

// placeOrder posts an order with a fresh Idempotency-Key.
func placeOrder(app *apptest.App, body any) *apptest.Response {
	c := app.Client()
	c.Headers = map[string]string{"Idempotency-Key": uuid.NewString()}
	return c.Post("/api/v1/orders", body)
}

func stockOf(app *apptest.App, id int64) int64 {
	return app.QueryInt(`SELECT stock_quantity FROM products WHERE id = $1`, id)
}

var orderNumberRe = regexp.MustCompile(`^ORD-\d{6}-[0-9ABCDEFGHJKMNPQRSTVWXYZ]{6}$`)

func TestCreateOrderPricesFromDatabase(t *testing.T) {
	f := setup(t)
	res := placeOrder(f.app, orderBody(map[int64]int{f.rice: 2, f.oil: 1}, "Dhaka")).Expect(http.StatusCreated).Data()

	// rice 420.00 x 2 + oil 190.00 = 1030.00; inside Dhaka 60.00 → 1090.00
	if res["subtotal_paisa"].(float64) != 103000 || res["delivery_charge_paisa"].(float64) != 6000 || res["total_paisa"].(float64) != 109000 {
		t.Fatalf("totals: %v", res)
	}
	if !orderNumberRe.MatchString(res["order_number"].(string)) {
		t.Fatalf("order number %v", res["order_number"])
	}
	tok := res["tracking_token"].(string)
	if len(tok) != 43 || res["status"] != "PENDING_PAYMENT" || res["payment_method"] != "BKASH" {
		t.Fatalf("response: %v", res)
	}
	acc := res["payment_account"].(map[string]any)
	if acc["number"] != "01812345678" || acc["account_type"] != "PERSONAL" || acc["instructions"] == nil {
		t.Fatalf("payment account: %v", acc)
	}
	due, _ := time.Parse(time.RFC3339, res["payment_due_at"].(string))
	if d := time.Until(due); d < 23*time.Hour || d > 25*time.Hour {
		t.Fatalf("payment_due_at in %v", d)
	}

	// Stored: normalized customer fields, token hash only, snapshots, movements, event.
	app := f.app
	if n := app.QueryInt(`SELECT count(*) FROM orders WHERE customer_phone = '01712345678' AND customer_name = 'Rahim Uddin'
		AND total_paisa = 109000 AND tracking_token_hash = sha256($1::bytea)`, tok); n != 1 {
		t.Fatal("order row not stored as expected (normalized phone/name, token hash)")
	}
	if n := app.QueryInt(`SELECT count(*) FROM orders WHERE tracking_token_hash = convert_to($1, 'UTF8')`, tok); n != 0 {
		t.Fatal("raw token must never be stored")
	}
	if n := app.QueryInt(`SELECT count(*) FROM order_items WHERE unit_price_paisa = 42000 AND regular_unit_price_paisa = 45000
		AND quantity = 2 AND line_total_paisa = 84000 AND product_name = 'Rice'`); n != 1 {
		t.Fatal("item snapshot")
	}
	if stockOf(app, f.rice) != 8 || stockOf(app, f.oil) != 1 {
		t.Fatal("stock not reserved")
	}
	if n := app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE movement_type = 'ORDER_RESERVED'`); n != 2 {
		t.Fatal("reserve movements")
	}
	if n := app.QueryInt(`SELECT count(*) FROM order_status_events WHERE to_status = 'PENDING_PAYMENT' AND actor_type = 'CUSTOMER'`); n != 1 {
		t.Fatal("status event")
	}

	// Outside Dhaka uses the other rate.
	res = placeOrder(app, orderBody(map[int64]int{f.oil: 1}, "Rajshahi")).Expect(http.StatusCreated).Data()
	if res["delivery_charge_paisa"].(float64) != 12000 || res["total_paisa"].(float64) != 31000 {
		t.Fatalf("outside Dhaka: %v", res)
	}
}

func TestCreateOrderRejectsClientPricesAndBadInput(t *testing.T) {
	f := setup(t)
	c := f.app.Client()
	c.Headers = map[string]string{"Idempotency-Key": uuid.NewString()}
	withPrice := `{"items":[{"product_id":1,"quantity":1,"unit_price_paisa":1}],"customer_name":"Ab","customer_phone":"01712345678",
		"shipping_address":"House 1, Road 2, City","district":"Dhaka","payment_method":"BKASH"}`
	c.Post("/api/v1/orders", withPrice).Expect(http.StatusBadRequest)
	withTotal := strings.Replace(withPrice, `,"unit_price_paisa":1`, "", 1)
	withTotal = strings.Replace(withTotal, `"payment_method":"BKASH"`, `"payment_method":"BKASH","total_paisa":1`, 1)
	c.Post("/api/v1/orders", withTotal).Expect(http.StatusBadRequest)

	// Missing idempotency key.
	f.app.Client().Post("/api/v1/orders", orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusBadRequest)

	bad := orderBody(map[int64]int{f.rice: 1}, "Atlantis")
	bad["customer_phone"] = "12345"
	bad["customer_name"] = "A"
	bad["shipping_address"] = "short"
	bad["payment_method"] = "COD"
	fields := placeOrder(f.app, bad).Expect(http.StatusUnprocessableEntity).ErrorFields()
	for k, v := range map[string]string{"customer_phone": "invalid_bd_phone", "customer_name": "too_short",
		"shipping_address": "too_short", "district": "invalid_district", "payment_method": "invalid_choice"} {
		if fields[k] != v {
			t.Errorf("%s = %v, want %s", k, fields[k], v)
		}
	}
	// Disabled method.
	nagad := orderBody(map[int64]int{f.rice: 1}, "Dhaka")
	nagad["payment_method"] = "NAGAD"
	if placeOrder(f.app, nagad).Expect(http.StatusUnprocessableEntity).ErrorFields()["payment_method"] != "not_available" {
		t.Fatal("disabled payment method must be rejected")
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM orders`); n != 0 {
		t.Fatal("no order may be written")
	}
}

func TestInsufficientStockWritesNothing(t *testing.T) {
	f := setup(t)
	res := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1, f.oil: 3}, "Dhaka")).Expect(http.StatusConflict)
	if res.ErrorCode() != "INSUFFICIENT_STOCK" {
		t.Fatalf("code %s", res.Body)
	}
	details := res.Map()["error"].(map[string]any)["details"].([]any)
	d := details[0].(map[string]any)
	if int64(d["product_id"].(float64)) != f.oil || d["requested"].(float64) != 3 || d["available"].(float64) != 2 {
		t.Fatalf("details %v", details)
	}
	unavail := placeOrder(f.app, orderBody(map[int64]int{f.inactive: 1}, "Dhaka")).Expect(http.StatusUnprocessableEntity)
	if unavail.ErrorCode() != "PRODUCT_UNAVAILABLE" {
		t.Fatalf("unavailable: %s", unavail.Body)
	}
	for _, table := range []string{"orders", "order_items", "order_status_events"} {
		if n := f.app.QueryInt(`SELECT count(*) FROM ` + table); n != 0 {
			t.Fatalf("%s has %d rows", table, n)
		}
	}
	if stockOf(f.app, f.rice) != 10 || stockOf(f.app, f.oil) != 2 {
		t.Fatal("stock changed")
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE order_id IS NOT NULL`); n != 0 {
		t.Fatal("movements written")
	}
}

func TestStoreClosedRejectsOrders(t *testing.T) {
	f := setup(t)
	f.app.Exec(`UPDATE store_settings SET store_open = false`)
	if res := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1}, "Dhaka")); res.Code != http.StatusConflict || res.ErrorCode() != "STORE_CLOSED" {
		t.Fatalf("closed store: %d %s", res.Code, res.Body)
	}
}

// TestConcurrentOrdersForLastItem: stock = 1 and 10 parallel orders → exactly one wins.
func TestConcurrentOrdersForLastItem(t *testing.T) {
	f := setup(t)
	f.app.Exec(`UPDATE products SET stock_quantity = 1 WHERE id = $1`, f.rice)

	const n = 10
	var wg sync.WaitGroup
	codes := make([]int, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			c := f.app.Client()
			c.IP = fmt.Sprintf("198.51.100.%d", i+1)
			c.Headers = map[string]string{"Idempotency-Key": uuid.NewString()}
			codes[i] = c.Post("/api/v1/orders", orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Code
		}(i)
	}
	close(start)
	wg.Wait()

	created, conflicts := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if created != 1 || conflicts != n-1 {
		t.Fatalf("created=%d conflicts=%d codes=%v", created, conflicts, codes)
	}
	if s := stockOf(f.app, f.rice); s != 0 {
		t.Fatalf("stock = %d, want 0", s)
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM orders`); n != 1 {
		t.Fatalf("orders = %d", n)
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM products WHERE stock_quantity < 0`); n != 0 {
		t.Fatal("negative stock")
	}
}

func TestIdempotentReplay(t *testing.T) {
	f := setup(t)
	key := uuid.NewString()
	c := f.app.Client()
	c.Headers = map[string]string{"Idempotency-Key": key}
	first := c.Post("/api/v1/orders", orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
	replay := c.Post("/api/v1/orders", orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusConflict)
	e := replay.Map()["error"].(map[string]any)
	if e["code"] != "ORDER_ALREADY_PLACED" || e["order_number"] != first["order_number"] {
		t.Fatalf("replay: %s", replay.Body)
	}
	if _, has := e["tracking_token"]; has {
		t.Fatal("replay must not return the tracking token")
	}

	// Parallel duplicates with one key: still exactly one order.
	key2 := uuid.NewString()
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cc := f.app.Client()
			cc.Headers = map[string]string{"Idempotency-Key": key2}
			codes[i] = cc.Post("/api/v1/orders", orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Code
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, code := range codes {
		if code == http.StatusCreated {
			ok++
		} else if code != http.StatusConflict {
			t.Errorf("status %d", code)
		}
	}
	if ok != 1 || f.app.QueryInt(`SELECT count(*) FROM orders`) != 2 || stockOf(f.app, f.rice) != 8 {
		t.Fatalf("parallel same key: created=%d orders=%d stock=%d", ok, f.app.QueryInt(`SELECT count(*) FROM orders`), stockOf(f.app, f.rice))
	}
}

func TestTracking(t *testing.T) {
	f := setup(t)
	res := placeOrder(f.app, orderBody(map[int64]int{f.rice: 2}, "Dhaka")).Expect(http.StatusCreated).Data()
	tok := res["tracking_token"].(string)
	f.app.Exec(`UPDATE orders SET admin_note = 'VIP customer, call first'`)

	tr := f.app.Client().Get("/api/v1/orders/track/" + tok).Expect(http.StatusOK)
	if tr.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("tracking must not be cached")
	}
	d := tr.Data()
	if d["order_number"] != res["order_number"] || d["status"] != "PENDING_PAYMENT" || d["customer_phone_masked"] != "017****5678" {
		t.Fatalf("tracking: %v", d)
	}
	if d["payment_account"].(map[string]any)["number"] != "01812345678" || d["payment"] != nil {
		t.Fatalf("payment info: %v", d)
	}
	if tl := d["timeline"].([]any); len(tl) != 1 || tl[0].(map[string]any)["status"] != "PENDING_PAYMENT" {
		t.Fatalf("timeline: %v", tl)
	}
	body := string(tr.Body)
	for _, secret := range []string{"01712345678", "VIP", "admin_note", "customer_ip", "198.51.100", `"id":`, "shipping_address", "tracking_token"} {
		if strings.Contains(body, secret) {
			t.Fatalf("tracking response leaks %q: %s", secret, body)
		}
	}
	allowed := map[string]bool{"order_number": true, "status": true, "created_at": true, "timeline": true, "items": true,
		"subtotal_paisa": true, "delivery_charge_paisa": true, "total_paisa": true, "customer_phone_masked": true, "district": true,
		"payment_method": true, "payment": true, "payment_account": true, "payment_due_at": true}
	for k := range d {
		if !allowed[k] {
			t.Fatalf("unexpected tracking key %q", k)
		}
	}

	// Wrong / malformed tokens: plain 404, no hint.
	other := strings.Repeat("A", 43)
	a := f.app.Client().Get("/api/v1/orders/track/" + other).Expect(http.StatusNotFound)
	b := f.app.Client().Get("/api/v1/orders/track/short").Expect(http.StatusNotFound)
	if a.ErrorCode() != "NOT_FOUND" || b.ErrorCode() != "NOT_FOUND" {
		t.Fatal("404 code")
	}
}

func TestExpiryJob(t *testing.T) {
	f := setup(t)
	expired := placeOrder(f.app, orderBody(map[int64]int{f.rice: 3}, "Dhaka")).Expect(http.StatusCreated).Data()
	submitted := placeOrder(f.app, orderBody(map[int64]int{f.oil: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
	fresh := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
	if stockOf(f.app, f.rice) != 6 || stockOf(f.app, f.oil) != 1 {
		t.Fatal("setup stock")
	}
	// Two orders are past due; one of them already has a submitted payment.
	f.app.Exec(`UPDATE orders SET payment_due_at = now() - interval '1 minute' WHERE order_number IN ($1, $2)`,
		expired["order_number"], submitted["order_number"])
	f.app.Exec(`UPDATE orders SET status = 'PAYMENT_SUBMITTED' WHERE order_number = $1`, submitted["order_number"])

	svc := order.NewService(f.app.Pool, f.app.Store, settings.NewService(f.app.Pool, f.app.Store))
	n, err := svc.ExpireUnpaid(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("expired %d, err %v", n, err)
	}
	status := func(num any) string {
		var s string
		_ = f.app.Pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE order_number = $1`, num).Scan(&s)
		return s
	}
	if status(expired["order_number"]) != "CANCELLED" || status(submitted["order_number"]) != "PAYMENT_SUBMITTED" || status(fresh["order_number"]) != "PENDING_PAYMENT" {
		t.Fatal("wrong statuses after expiry")
	}
	if stockOf(f.app, f.rice) != 9 {
		t.Fatalf("stock after expiry = %d, want 9", stockOf(f.app, f.rice))
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM order_status_events WHERE to_status = 'CANCELLED' AND actor_type = 'SYSTEM'`); n != 1 {
		t.Fatal("system event")
	}
	// Running again changes nothing.
	n, err = svc.ExpireUnpaid(context.Background())
	if err != nil || n != 0 || stockOf(f.app, f.rice) != 9 {
		t.Fatalf("second run: n=%d err=%v stock=%d", n, err, stockOf(f.app, f.rice))
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE movement_type = 'ORDER_RELEASED'`); n != 1 {
		t.Fatalf("released movements = %d", n)
	}
	// A cancelled order can no longer be tracked as payable.
	tok := expired["tracking_token"].(string)
	if d := f.app.Client().Get("/api/v1/orders/track/" + tok).Expect(http.StatusOK).Data(); d["status"] != "CANCELLED" || d["payment_account"] != nil {
		t.Fatalf("tracking after cancel: %v", d)
	}
}

func TestRunExpiryJobStopsOnCancel(t *testing.T) {
	f := setup(t)
	svc := order.NewService(f.app.Pool, f.app.Store, settings.NewService(f.app.Pool, f.app.Store))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.RunExpiryJob(ctx, 50*time.Millisecond, discardLogger())
		close(done)
	}()
	time.Sleep(120 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("expiry job did not stop")
	}
}

func TestOrderNumberFormat(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		n := order.NewOrderNumber(time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)) // 02:00 next day in Dhaka
		if !strings.HasPrefix(n, "ORD-261202-") || !orderNumberRe.MatchString(n) {
			t.Fatalf("bad order number %s", n)
		}
		seen[n] = true
	}
	if len(seen) < 495 {
		t.Fatalf("too many collisions: %d unique of 500", len(seen))
	}
}
