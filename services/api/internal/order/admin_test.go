package order_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
)

// TestPatchStatusEveryPair sends PATCH for all 9 × 9 status pairs and expects
// 200 exactly where CanTransition(from, to, ADMIN) allows it, 409 otherwise.
func TestPatchStatusEveryPair(t *testing.T) {
	f := setup(t)
	f.app.Exec(`UPDATE products SET stock_quantity = 1000 WHERE id = $1`, f.rice)
	ok, refused := 0, 0
	for _, from := range order.AllStatuses {
		for _, to := range order.AllStatuses {
			created := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
			num := created["order_number"]
			id := f.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, num)
			f.app.Exec(`UPDATE orders SET status = $2 WHERE id = $1`, id, from)
			res := f.admin.Patch(fmt.Sprintf("/api/v1/admin/orders/%d/status", id), map[string]any{"status": to, "note": "test reason"})
			want := http.StatusConflict
			if order.CanTransition(from, to, order.ActorAdmin) {
				want = http.StatusOK
			}
			if res.Code != want {
				t.Errorf("%s → %s: got %d, want %d (%s)", from, to, res.Code, want, res.Body)
				continue
			}
			if want == http.StatusOK {
				ok++
				if res.Data()["status"] != to {
					t.Errorf("%s → %s: response status %v", from, to, res.Data()["status"])
				}
			} else {
				refused++
				if res.ErrorCode() != "INVALID_STATUS_TRANSITION" {
					t.Errorf("%s → %s: code %s", from, to, res.ErrorCode())
				}
			}
		}
	}
	if ok != 9 || refused != 72 { // 9 admin edges in PLAN §6.4
		t.Fatalf("allowed=%d refused=%d", ok, refused)
	}
}

func TestCancelReleasesStockAndNeedsReason(t *testing.T) {
	f := setup(t)
	created := placeOrder(f.app, orderBody(map[int64]int{f.rice: 4}, "Dhaka")).Expect(http.StatusCreated).Data()
	id := f.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, created["order_number"])
	path := fmt.Sprintf("/api/v1/admin/orders/%d/status", id)

	if res := f.admin.Patch(path, map[string]any{"status": "CANCELLED"}); res.ErrorCode() != "REASON_REQUIRED" {
		t.Fatalf("no reason: %s", res.Body)
	}
	// Verified then cancelled (refund happens outside the system).
	f.app.Exec(`UPDATE orders SET status = 'PAYMENT_VERIFIED' WHERE id = $1`, id)
	d := f.admin.Patch(path, map[string]any{"status": "CANCELLED", "note": "Customer asked to cancel, refunded by bKash"}).Expect(http.StatusOK).Data()
	if d["status"] != "CANCELLED" || d["stock_released"] != true || d["cancellation_reason"] != "Customer asked to cancel, refunded by bKash" {
		t.Fatalf("cancel: %v", d)
	}
	if stockOf(f.app, f.rice) != 10 {
		t.Fatalf("stock = %d", stockOf(f.app, f.rice))
	}
	if len(d["next_statuses"].([]any)) != 0 {
		t.Fatal("cancelled is terminal")
	}
	f.admin.Patch(path, map[string]any{"status": "CONFIRMED"}).Expect(http.StatusConflict)
	if n := f.app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'order.status_change'`); n != 1 {
		t.Fatal("audit")
	}
	// The timeline keeps the internal note for admins.
	tl := d["timeline"].([]any)
	last := tl[len(tl)-1].(map[string]any)
	if last["note"] != "Customer asked to cancel, refunded by bKash" || last["admin_name"] != "Test Admin" {
		t.Fatalf("timeline: %v", last)
	}
}

func TestCancelClosesPendingPayment(t *testing.T) {
	f := setup(t)
	created := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
	f.app.Exec(`UPDATE orders SET status = 'PAYMENT_SUBMITTED'`)
	f.app.Exec(`INSERT INTO payments (order_id, method, transaction_id, sender_phone, amount_paisa)
		SELECT id, 'BKASH', 'TRX123456', '01912345678', total_paisa FROM orders`)
	id := f.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, created["order_number"])
	f.admin.Patch(fmt.Sprintf("/api/v1/admin/orders/%d/status", id), map[string]any{"status": "CANCELLED", "note": "Out of area"}).Expect(http.StatusOK)
	if n := f.app.QueryInt(`SELECT count(*) FROM payments WHERE status = 'REJECTED' AND rejection_reason = 'Order cancelled: Out of area'`); n != 1 {
		t.Fatal("pending payment must be closed when the order is cancelled")
	}
}

func TestAdminOrderListAndDetail(t *testing.T) {
	f := setup(t)
	a := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
	other := orderBody(map[int64]int{f.oil: 1}, "Sylhet")
	other["customer_name"] = "Karim Mia"
	other["customer_phone"] = "01898765432"
	placeOrder(f.app, other).Expect(http.StatusCreated)

	list := func(q string) []map[string]any {
		return f.admin.Get("/api/v1/admin/orders?" + q).Expect(http.StatusOK).List()
	}
	if n := len(list("")); n != 2 {
		t.Fatalf("all = %d", n)
	}
	if l := list("q=karim"); len(l) != 1 || l[0]["customer_phone"] != "01898765432" {
		t.Fatalf("by name: %v", l)
	}
	if l := list("q=%2B8801898765432"); len(l) != 1 {
		t.Fatalf("by phone: %v", l)
	}
	if l := list("q=98765"); len(l) != 1 {
		t.Fatalf("by partial phone: %v", l)
	}
	if l := list("q=" + a["order_number"].(string)[4:]); len(l) != 1 || l[0]["order_number"] != a["order_number"] {
		t.Fatalf("by order number: %v", l)
	}
	if l := list("status=PAYMENT_SUBMITTED"); len(l) != 0 {
		t.Fatal("status filter")
	}
	if l := list("from=2000-01-01&to=2000-01-02"); len(l) != 0 {
		t.Fatal("date filter")
	}
	f.admin.Get("/api/v1/admin/orders?status=NOPE&from=yesterday").Expect(http.StatusUnprocessableEntity)

	id := f.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, a["order_number"])
	d := f.admin.Get(fmt.Sprintf("/api/v1/admin/orders/%d", id)).Expect(http.StatusOK).Data()
	if d["customer_phone"] != "01712345678" || d["shipping_address"] == nil || len(d["items"].([]any)) != 1 {
		t.Fatalf("detail: %v", d)
	}
	next := d["next_statuses"].([]any)
	if len(next) != 1 || next[0] != "CANCELLED" {
		t.Fatalf("next statuses from PENDING_PAYMENT: %v", next)
	}
	f.admin.Get("/api/v1/admin/orders/999999").Expect(http.StatusNotFound)
	f.app.Client().Get("/api/v1/admin/orders").Expect(http.StatusUnauthorized)
}

func TestRegenerateTrackingLink(t *testing.T) {
	f := setup(t)
	a := placeOrder(f.app, orderBody(map[int64]int{f.rice: 1}, "Dhaka")).Expect(http.StatusCreated).Data()
	oldTok := a["tracking_token"].(string)
	id := f.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, a["order_number"])
	l := f.admin.Post(fmt.Sprintf("/api/v1/admin/orders/%d/tracking-link", id), nil).Expect(http.StatusOK).Data()
	newTok := l["tracking_token"].(string)
	if newTok == oldTok || !strings.HasPrefix(l["tracking_url"].(string), "http://localhost:3000/order/track/") {
		t.Fatalf("link: %v", l)
	}
	f.app.Client().Get("/api/v1/orders/track/" + oldTok).Expect(http.StatusNotFound)
	f.app.Client().Get("/api/v1/orders/track/" + newTok).Expect(http.StatusOK)
	if n := f.app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'order.tracking_link_regenerated'`); n != 1 {
		t.Fatal("audit")
	}
}
