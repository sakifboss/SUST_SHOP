// Package tests holds API integration tests: the real router against a real
// test database, driving complete business flows over HTTP.
package tests

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

type shop struct {
	app       *apptest.App
	admin     *apptest.Client
	productID int64
}

func pngBytes() []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	return buf.Bytes()
}

// newShop: admin logs in, configures payments, creates a category and a product with an image.
func newShop(t *testing.T) *shop {
	t.Helper()
	app := apptest.New(t)
	admin := app.Admin()
	admin.Put("/api/v1/admin/settings", map[string]any{
		"business_name": "Flow Shop", "whatsapp_number": "01712345678",
		"delivery_charge_inside_dhaka_paisa": 6000, "delivery_charge_outside_dhaka_paisa": 12000,
		"bkash_enabled": true, "bkash_number": "01812345678", "bkash_account_type": "PERSONAL",
		"payment_window_hours": 24, "store_open": true,
	}).Expect(http.StatusOK)
	cat := admin.Post("/api/v1/admin/categories", map[string]any{"name": "Grocery"}).Expect(http.StatusCreated).Data()
	p := admin.Post("/api/v1/admin/products", map[string]any{
		"category_id": cat["id"], "name": "Miniket Rice 5kg", "regular_price_paisa": 45000, "sale_price_paisa": 42000, "stock_quantity": 10,
	}).Expect(http.StatusCreated).Data()
	pid := int64(p["id"].(float64))
	admin.Post(fmt.Sprintf("/api/v1/admin/products/%d/images", pid), apptest.NewMultipart().File("images", "rice.png", pngBytes()).Done()).
		Expect(http.StatusCreated)
	return &shop{app: app, admin: admin, productID: pid}
}

func (s *shop) stock() int64 {
	return s.app.QueryInt(`SELECT stock_quantity FROM products WHERE id = $1`, s.productID)
}

// placeOrder runs the customer side: browse → quote → order. Returns the order response.
func (s *shop) placeOrder(t *testing.T, qty int) map[string]any {
	t.Helper()
	customer := s.app.Client()
	list := customer.Get("/api/v1/products?q=rice").Expect(http.StatusOK).List()
	if len(list) != 1 || list[0]["primary_image_url"] == nil {
		t.Fatalf("storefront listing: %v", list)
	}
	items := []map[string]any{{"product_id": s.productID, "quantity": qty}}
	quote := customer.Post("/api/v1/checkout/quote", map[string]any{"items": items, "district": "Dhaka"}).Expect(http.StatusOK).Data()
	customer.Headers = map[string]string{"Idempotency-Key": uuid.NewString()}
	order := customer.Post("/api/v1/orders", map[string]any{
		"items": items, "customer_name": "Rahim Uddin", "customer_phone": "01755512345",
		"shipping_address": "House 10, Road 3, Mirpur", "district": "Dhaka", "payment_method": "BKASH",
	}).Expect(http.StatusCreated).Data()
	if order["total_paisa"] != quote["total_paisa"] {
		t.Fatalf("order total %v must equal quote total %v", order["total_paisa"], quote["total_paisa"])
	}
	return order
}

func (s *shop) pay(t *testing.T, token, trx string, amount int64) {
	t.Helper()
	s.app.Client().Post("/api/v1/orders/"+token+"/payment", apptest.NewMultipart().
		Field("transaction_id", trx).Field("sender_phone", "01912345678").Field("amount_paisa", fmt.Sprint(amount)).
		File("screenshot", "proof.png", pngBytes()).Done()).Expect(http.StatusCreated)
}

func (s *shop) trackingStatus(t *testing.T, token string) string {
	t.Helper()
	return s.app.Client().Get("/api/v1/orders/track/" + token).Expect(http.StatusOK).Data()["status"].(string)
}

func (s *shop) paymentID(t *testing.T) int64 {
	t.Helper()
	list := s.admin.Get("/api/v1/admin/payments?status=PENDING_VERIFICATION").Expect(http.StatusOK).List()
	if len(list) != 1 {
		t.Fatalf("pending payments: %v", list)
	}
	return int64(list[0]["id"].(float64))
}

// TestFullOrderFlow: admin creates product → customer quotes → orders → submits
// payment → admin verifies & confirms → ships → delivers.
func TestFullOrderFlow(t *testing.T) {
	s := newShop(t)
	order := s.placeOrder(t, 3)
	token := order["tracking_token"].(string)
	// 3 × 420.00 + 60.00 delivery = 1320.00
	if order["total_paisa"].(float64) != 132000 || s.stock() != 7 {
		t.Fatalf("order total %v stock %d", order["total_paisa"], s.stock())
	}

	s.pay(t, token, "8N7A6B5C4D", 132000)
	if st := s.trackingStatus(t, token); st != "PAYMENT_SUBMITTED" {
		t.Fatalf("after payment: %s", st)
	}

	pid := s.paymentID(t)
	s.admin.Get(fmt.Sprintf("/api/v1/admin/payments/%d/screenshot", pid)).Expect(http.StatusOK)
	s.admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/verify", pid), map[string]any{"confirm_order": true}).Expect(http.StatusOK)
	if st := s.trackingStatus(t, token); st != "CONFIRMED" {
		t.Fatalf("after verify: %s", st)
	}

	orderID := s.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, order["order_number"])
	for _, next := range []string{"PROCESSING", "SHIPPED", "DELIVERED"} {
		s.admin.Patch(fmt.Sprintf("/api/v1/admin/orders/%d/status", orderID), map[string]any{"status": next}).Expect(http.StatusOK)
	}
	tr := s.app.Client().Get("/api/v1/orders/track/" + token).Expect(http.StatusOK).Data()
	if tr["status"] != "DELIVERED" || len(tr["timeline"].([]any)) != 7 {
		t.Fatalf("final tracking: %v", tr)
	}

	stats := s.admin.Get("/api/v1/admin/dashboard/stats").Expect(http.StatusOK).Data()
	if stats["completed_orders"].(float64) != 1 || stats["total_sales_paisa"].(float64) != 132000 || stats["revenue_paisa"].(float64) != 126000 {
		t.Fatalf("stats: %v", stats)
	}
	if s.stock() != 7 {
		t.Fatal("delivered order keeps its stock reserved")
	}
	// Best sellers now reflect the sale.
	if list := s.app.Client().Get("/api/v1/products?sort=best_selling").List(); len(list) != 1 {
		t.Fatal("best selling listing")
	}
}

// TestRejectFlowRestoresStock: a rejected payment ends the order and returns stock exactly once.
func TestRejectFlowRestoresStock(t *testing.T) {
	s := newShop(t)
	order := s.placeOrder(t, 4)
	token := order["tracking_token"].(string)
	if s.stock() != 6 {
		t.Fatalf("stock after order = %d", s.stock())
	}
	s.pay(t, token, "FAKE123456", 132000)
	pid := s.paymentID(t)
	s.admin.Post(fmt.Sprintf("/api/v1/admin/payments/%d/reject", pid), map[string]any{"reason": "TrxID not found in our bKash statement"}).
		Expect(http.StatusOK)
	if s.stock() != 10 {
		t.Fatalf("stock after reject = %d", s.stock())
	}
	tr := s.app.Client().Get("/api/v1/orders/track/" + token).Expect(http.StatusOK).Data()
	if tr["status"] != "PAYMENT_REJECTED" || tr["payment"].(map[string]any)["rejection_reason"] != "TrxID not found in our bKash statement" {
		t.Fatalf("tracking: %v", tr)
	}
	// Terminal: no further changes, no second release.
	orderID := s.app.QueryInt(`SELECT id FROM orders WHERE order_number = $1`, order["order_number"])
	s.admin.Patch(fmt.Sprintf("/api/v1/admin/orders/%d/status", orderID), map[string]any{"status": "CANCELLED", "note": "x"}).Expect(http.StatusConflict)
	s.app.Client().Post("/api/v1/orders/"+token+"/payment", apptest.NewMultipart().
		Field("transaction_id", "OTHER12345").Field("sender_phone", "01912345678").Field("amount_paisa", "132000").Done()).
		Expect(http.StatusConflict)
	if s.stock() != 10 || s.app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE movement_type = 'ORDER_RELEASED'`) != 1 {
		t.Fatal("stock must be restored exactly once")
	}
}
