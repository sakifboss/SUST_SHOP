package payment_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

// reviewFixture: one order (total 560.00) with a submitted payment; returns the admin client and payment id.
func reviewFixture(t *testing.T, amount string, withScreenshot bool) (*fx, *apptest.Client, int64) {
	t.Helper()
	f := setup(t)
	m := form("TRX777777", "01912345678", amount)
	if withScreenshot {
		m = m.File("screenshot", "p.png", pngBytes())
	}
	submit(f, f.token, m).Expect(http.StatusCreated)
	admin := f.app.Client()
	admin.Login("owner", apptest.DefaultPassword).Expect(http.StatusOK)
	return f, admin, f.app.QueryInt(`SELECT id FROM payments`)
}

func orderStatus(f *fx) string {
	var s string
	_ = f.app.Pool.QueryRow(t0, `SELECT status FROM orders LIMIT 1`).Scan(&s)
	return s
}

func TestVerifyMatchingAmount(t *testing.T) {
	f, admin, id := reviewFixture(t, "56000", false)
	list := admin.Get("/api/v1/admin/payments?status=PENDING_VERIFICATION").Expect(http.StatusOK).List()
	if len(list) != 1 || list[0]["amount_matches"] != true || list[0]["order_total_paisa"].(float64) != 56000 {
		t.Fatalf("list: %v", list)
	}
	res := admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/verify", id), map[string]any{"note": "Checked in bKash app"}).Expect(http.StatusOK).Data()
	if res["status"] != "VERIFIED" || res["reviewer_name"] != "Test Admin" || res["order_status"] != "PAYMENT_VERIFIED" {
		t.Fatalf("verify: %v", res)
	}
	if orderStatus(f) != "PAYMENT_VERIFIED" {
		t.Fatal("order status")
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'payment.verify'`); n != 1 {
		t.Fatal("audit")
	}
	// Reviewing twice → 409.
	if r := admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/verify", id), map[string]any{}); r.ErrorCode() != "PAYMENT_NOT_PENDING" {
		t.Fatalf("second verify: %s", r.Body)
	}
	if r := admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/reject", id), map[string]any{"reason": "nope"}); r.Code != http.StatusConflict {
		t.Fatal("reject after verify must be 409")
	}
}

func TestVerifyAmountMismatchNeedsAcknowledgement(t *testing.T) {
	f, admin, id := reviewFixture(t, "50000", false)
	detail := admin.Get(fmt.Sprintf("/api/v1/admin/payments/%d", id)).Expect(http.StatusOK).Data()
	if detail["amount_matches"] != false {
		t.Fatal("mismatch flag")
	}
	res := admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/verify", id), map[string]any{}).Expect(http.StatusUnprocessableEntity)
	if res.ErrorCode() != "AMOUNT_MISMATCH" || orderStatus(f) != "PAYMENT_SUBMITTED" {
		t.Fatalf("mismatch: %s", res.Body)
	}
	res = admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/verify", id),
		map[string]any{"acknowledge_amount_mismatch": true, "confirm_order": true, "note": "Customer paid 60 less, delivery fee collected in cash"}).
		Expect(http.StatusOK)
	if res.Data()["order_status"] != "CONFIRMED" || orderStatus(f) != "CONFIRMED" {
		t.Fatalf("verify+confirm: %s", res.Body)
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM order_status_events WHERE to_status IN ('PAYMENT_VERIFIED','CONFIRMED') AND actor_type = 'ADMIN'`); n != 2 {
		t.Fatalf("events = %d", n)
	}
}

func TestRejectRestoresStockOnce(t *testing.T) {
	f, admin, id := reviewFixture(t, "56000", false)
	stock := func() int64 { return f.app.QueryInt(`SELECT stock_quantity FROM products LIMIT 1`) }
	if stock() != 9 {
		t.Fatalf("stock before = %d", stock())
	}
	if f := admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/reject", id), map[string]any{"reason": " "}).
		Expect(http.StatusUnprocessableEntity).ErrorFields(); f["reason"] != "required" {
		t.Fatalf("reason required: %v", f)
	}
	res := admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/reject", id), map[string]any{"reason": "TrxID not found in our bKash account"}).
		Expect(http.StatusOK).Data()
	if res["status"] != "REJECTED" || res["order_status"] != "PAYMENT_REJECTED" || stock() != 10 {
		t.Fatalf("reject: %v stock=%d", res, stock())
	}
	// A second reject is refused and stock stays restored once.
	admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/reject", id), map[string]any{"reason": "again"}).Expect(http.StatusConflict)
	if stock() != 10 || f.app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE movement_type = 'ORDER_RELEASED'`) != 1 {
		t.Fatal("stock restored more than once")
	}
	// The customer sees the reason on the tracking page.
	tr := f.app.Client().Get("/api/v1/orders/track/" + f.token).Expect(http.StatusOK).Data()
	if tr["payment"].(map[string]any)["rejection_reason"] != "TrxID not found in our bKash account" {
		t.Fatalf("tracking: %v", tr)
	}
}

func TestScreenshotEndpoint(t *testing.T) {
	f, admin, id := reviewFixture(t, "56000", true)
	path := fmt.Sprintf("/api/v1/admin/payments/%d/screenshot", id)
	f.app.Client().Get(path).Expect(http.StatusUnauthorized)
	res := admin.Get(path).Expect(http.StatusOK)
	if res.Header.Get("Content-Type") != "image/png" || !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("headers: %v", res.Header)
	}
	if len(res.Body) == 0 || string(res.Body[1:4]) != "PNG" {
		t.Fatal("body is not the png")
	}
	if d := admin.Get(fmt.Sprintf("/api/v1/admin/payments/%d", id)).Data(); d["screenshot_url"] != path {
		t.Fatalf("screenshot_url = %v", d["screenshot_url"])
	}
	admin.Get("/api/v1/admin/payments/999999/screenshot").Expect(http.StatusNotFound)
}

func TestReviewRequiresCSRF(t *testing.T) {
	_, admin, id := reviewFixture(t, "56000", false)
	admin.CSRFToken = ""
	admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/verify", id), map[string]any{}).Expect(http.StatusForbidden)
}
