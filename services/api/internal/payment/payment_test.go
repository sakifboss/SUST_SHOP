package payment_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/payment"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

type fx struct {
	app   *apptest.App
	token string
	total int64
}

func setup(t *testing.T) *fx {
	t.Helper()
	app := apptest.New(t)
	c := app.Admin()
	cat := c.Post("/api/v1/admin/categories", map[string]any{"name": "Grocery"}).Expect(http.StatusCreated).Data()
	p := c.Post("/api/v1/admin/products", map[string]any{"category_id": cat["id"], "name": "Rice", "regular_price_paisa": 50000, "stock_quantity": 10}).
		Expect(http.StatusCreated).Data()
	c.Put("/api/v1/admin/settings", map[string]any{
		"business_name": "Shop", "delivery_charge_inside_dhaka_paisa": 6000, "delivery_charge_outside_dhaka_paisa": 12000,
		"payment_window_hours": 24, "store_open": true, "bkash_enabled": true, "bkash_number": "01812345678", "bkash_account_type": "PERSONAL",
	}).Expect(http.StatusOK)
	return &fx{app: app, token: newOrder(t, app, p["id"]), total: 56000}
}

func newOrder(t *testing.T, app *apptest.App, productID any) string {
	t.Helper()
	cl := app.Client()
	cl.Headers = map[string]string{"Idempotency-Key": uuid.NewString()}
	res := cl.Post("/api/v1/orders", map[string]any{
		"items": []map[string]any{{"product_id": productID, "quantity": 1}}, "customer_name": "Karim", "customer_phone": "01712345678",
		"shipping_address": "House 1, Road 2, Dhaka", "district": "Dhaka", "payment_method": "BKASH",
	}).Expect(http.StatusCreated).Data()
	return res["tracking_token"].(string)
}

func pngBytes() []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return buf.Bytes()
}

func form(trx, sender, amount string) *apptest.Multipart {
	return apptest.NewMultipart().Field("transaction_id", trx).Field("sender_phone", sender).Field("amount_paisa", amount)
}

func submit(f *fx, token string, m *apptest.Multipart) *apptest.Response {
	return f.app.Client().Post("/api/v1/orders/"+token+"/payment", m.Done())
}

func TestSubmitPaymentSuccess(t *testing.T) {
	f := setup(t)
	res := submit(f, f.token, form(" 8n7a 6b5c4d ", "+8801912345678", "56000").File("screenshot", "proof.png", pngBytes())).
		Expect(http.StatusCreated).Data()
	if res["order_status"] != "PAYMENT_SUBMITTED" || res["payment_status"] != "PENDING_VERIFICATION" || res["transaction_id"] != "8N7A6B5C4D" {
		t.Fatalf("response: %v", res)
	}
	// Never verified automatically.
	if n := f.app.QueryInt(`SELECT count(*) FROM payments WHERE status = 'PENDING_VERIFICATION' AND reviewed_by IS NULL
		AND sender_phone = '01912345678' AND amount_paisa = 56000 AND method = 'BKASH' AND screenshot_key LIKE 'payments/%'`); n != 1 {
		t.Fatal("payment row")
	}
	if n := f.app.QueryInt(`SELECT count(*) FROM order_status_events WHERE from_status = 'PENDING_PAYMENT' AND to_status = 'PAYMENT_SUBMITTED' AND actor_type = 'CUSTOMER'`); n != 1 {
		t.Fatal("status event")
	}
	// The screenshot is private: on disk under private/, never under public/ or /uploads.
	var key string
	_ = f.app.Pool.QueryRow(context.Background(), `SELECT screenshot_key FROM payments`).Scan(&key)
	if _, err := os.Stat(filepath.Join(f.app.Store.PublicDir(), "..", "private", filepath.FromSlash(key))); err != nil {
		t.Fatalf("private file missing: %v", err)
	}
	f.app.Client().Get("/uploads/" + key).Expect(http.StatusNotFound)

	tr := f.app.Client().Get("/api/v1/orders/track/" + f.token).Expect(http.StatusOK)
	d := tr.Data()
	if d["status"] != "PAYMENT_SUBMITTED" || d["payment"].(map[string]any)["status"] != "PENDING_VERIFICATION" || d["payment_account"] != nil {
		t.Fatalf("tracking: %v", d)
	}
	if strings.Contains(string(tr.Body), "screenshot") || strings.Contains(string(tr.Body), "01912345678") {
		t.Fatal("tracking leaks screenshot key or sender phone")
	}
}

func TestSubmitPaymentWrongState(t *testing.T) {
	f := setup(t)
	submit(f, f.token, form("TRX111111", "01912345678", "56000")).Expect(http.StatusCreated)
	// Second submission for the same order → 409 (order is no longer PENDING_PAYMENT).
	res := submit(f, f.token, form("TRX222222", "01912345678", "56000"))
	if res.Code != http.StatusConflict || res.ErrorCode() != "ORDER_NOT_AWAITING_PAYMENT" {
		t.Fatalf("second submission: %d %s", res.Code, res.Body)
	}
	// Cancelled order → 409.
	f.app.Exec(`UPDATE orders SET status = 'CANCELLED'`)
	submit(f, f.token, form("TRX333333", "01912345678", "56000")).Expect(http.StatusConflict)
}

func TestSubmitPaymentDeadlinePassed(t *testing.T) {
	f := setup(t)
	f.app.Exec(`UPDATE orders SET payment_due_at = now() - interval '1 minute'`)
	if res := submit(f, f.token, form("TRX111111", "01912345678", "56000")); res.ErrorCode() != "PAYMENT_DEADLINE_PASSED" {
		t.Fatalf("got %d %s", res.Code, res.Body)
	}
}

func TestDuplicateTransactionID(t *testing.T) {
	f := setup(t)
	productID := f.app.QueryInt(`SELECT id FROM products LIMIT 1`)
	other := newOrder(t, f.app, productID)
	submit(f, f.token, form("DUP123456", "01912345678", "56000")).Expect(http.StatusCreated)
	res := submit(f, other, form("dup123456", "01912345678", "56000"))
	if res.Code != http.StatusConflict || res.ErrorCode() != "DUPLICATE_TRANSACTION" || res.ErrorFields()["transaction_id"] != "already_used" {
		t.Fatalf("duplicate: %d %s", res.Code, res.Body)
	}
	// Nothing changed for the second order.
	var status string
	_ = f.app.Pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE tracking_token_hash = sha256($1::bytea)`, other).Scan(&status)
	if status != "PENDING_PAYMENT" {
		t.Fatalf("second order status %s", status)
	}
	// After a rejection the TrxID can be used again (index excludes REJECTED).
	f.app.Exec(`UPDATE payments SET status = 'REJECTED', reviewed_by = (SELECT id FROM admin_users LIMIT 1), reviewed_at = now(), rejection_reason = 'Not found'`)
	submit(f, other, form("DUP123456", "01912345678", "56000")).Expect(http.StatusCreated)
}

func TestSubmitPaymentValidationAndFiles(t *testing.T) {
	f := setup(t)
	fields := submit(f, f.token, form("ab", "12345", "-5")).Expect(http.StatusUnprocessableEntity).ErrorFields()
	if fields["transaction_id"] != "invalid_transaction_id" || fields["sender_phone"] != "invalid_bd_phone" || fields["amount_paisa"] != "too_small" {
		t.Fatalf("fields: %v", fields)
	}
	if f2 := submit(f, f.token, apptest.NewMultipart()).Expect(http.StatusUnprocessableEntity).ErrorFields(); f2["transaction_id"] != "required" || f2["amount_paisa"] != "required" {
		t.Fatalf("required: %v", f2)
	}
	if f3 := submit(f, f.token, form("TRX111111", "01912345678", "12.50")).Expect(http.StatusUnprocessableEntity).ErrorFields(); f3["amount_paisa"] != "invalid_integer" {
		t.Fatalf("decimal amount: %v", f3)
	}
	// Bad file type → 415; too large → 413.
	submit(f, f.token, form("TRX111111", "01912345678", "56000").File("screenshot", "x.png", []byte("not an image at all"))).
		Expect(http.StatusUnsupportedMediaType)
	big := append(pngBytes(), bytes.Repeat([]byte{0}, 5<<20)...)
	submit(f, f.token, form("TRX111111", "01912345678", "56000").File("screenshot", "x.png", big)).Expect(http.StatusRequestEntityTooLarge)
	// JSON body → 415.
	f.app.Client().Post("/api/v1/orders/"+f.token+"/payment", map[string]any{"transaction_id": "TRX111111"}).Expect(http.StatusUnsupportedMediaType)

	// Nothing was written and no stray private files remain.
	if n := f.app.QueryInt(`SELECT count(*) FROM payments`); n != 0 {
		t.Fatal("no payment expected")
	}
	entries, _ := os.ReadDir(filepath.Join(f.app.Store.PublicDir(), "..", "private"))
	if len(entries) != 0 {
		t.Fatalf("private dir should be empty, has %d entries", len(entries))
	}
}

func TestUnknownTokenIs404(t *testing.T) {
	f := setup(t)
	submit(f, strings.Repeat("Z", 43), form("TRX111111", "01912345678", "56000")).Expect(http.StatusNotFound)
	submit(f, "bad", form("TRX111111", "01912345678", "56000")).Expect(http.StatusNotFound)
}

func TestNormalizeTransactionID(t *testing.T) {
	if got := payment.NormalizeTransactionID(" 8n7a 6b5c\t4d "); got != "8N7A6B5C4D" {
		t.Fatalf("got %q", got)
	}
}
