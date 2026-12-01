package tests

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

type route struct{ method, path string }

func allRoutes(t *testing.T, h http.Handler) []route {
	t.Helper()
	routes, ok := h.(chi.Routes)
	if !ok {
		t.Fatal("router is not a chi.Routes")
	}
	var out []route
	err := chi.Walk(routes, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out = append(out, route{method, path})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path+out[i].method < out[j].path+out[j].method })
	return out
}

func concrete(path string) string {
	r := strings.NewReplacer("{id}", "1", "{imageId}", "1", "{slug}", "x", "{token}", strings.Repeat("a", 43), "/*", "/x.png")
	return r.Replace(path)
}

// TestEveryAdminRouteRequiresAuthAndCSRF walks the real router: every admin route
// except login answers 401 without a session, and every admin mutation answers
// 403 with a session but without the CSRF token.
func TestEveryAdminRouteRequiresAuthAndCSRF(t *testing.T) {
	app := apptest.New(t)
	admin := app.Admin()
	token := admin.CSRFToken
	checked, mutations := 0, 0
	for _, r := range allRoutes(t, app.Handler) {
		if !strings.HasPrefix(r.path, "/api/v1/admin/") || r.path == "/api/v1/admin/auth/login" {
			continue
		}
		checked++
		if res := app.Client().Request(r.method, concrete(r.path), nil); res.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without session: %d, want 401", r.method, r.path, res.Code)
		}
		if r.method == http.MethodGet {
			continue
		}
		mutations++
		admin.CSRFToken = ""
		if res := admin.Request(r.method, concrete(r.path), map[string]any{}); res.Code != http.StatusForbidden {
			t.Errorf("%s %s without CSRF: %d, want 403", r.method, r.path, res.Code)
		}
		admin.CSRFToken = token
		evil := *admin
		evil.Origin = "https://evil.example.com"
		if res := evil.Request(r.method, concrete(r.path), map[string]any{}); res.Code != http.StatusForbidden {
			t.Errorf("%s %s from a foreign origin: %d, want 403", r.method, r.path, res.Code)
		}
	}
	if checked < 30 || mutations < 18 {
		t.Fatalf("only %d admin routes (%d mutations) found — router walk broken?", checked, mutations)
	}
}

// TestPublicRouteInventory pins the public surface so a new public route is a deliberate change.
func TestPublicRouteInventory(t *testing.T) {
	app := apptest.New(t)
	var public []string
	for _, r := range allRoutes(t, app.Handler) {
		if !strings.HasPrefix(r.path, "/api/v1/admin/") || r.path == "/api/v1/admin/auth/login" {
			public = append(public, r.method+" "+r.path)
		}
	}
	want := []string{
		"GET /api/v1/categories", "GET /api/v1/categories/{slug}", "POST /api/v1/checkout/quote", "GET /api/v1/health",
		"POST /api/v1/orders", "GET /api/v1/orders/track/{token}", "POST /api/v1/orders/{token}/payment",
		"GET /api/v1/products", "GET /api/v1/products/{slug}", "GET /api/v1/store",
		"POST /api/v1/admin/auth/login", "GET /uploads/*",
	}
	sort.Strings(public)
	sort.Strings(want)
	if strings.Join(public, "\n") != strings.Join(want, "\n") {
		t.Fatalf("public routes changed:\n%s", strings.Join(public, "\n"))
	}
}

func TestPublicJSONHasNoSensitiveFields(t *testing.T) {
	s := newShop(t)
	order := s.placeOrder(t, 1)
	token := order["tracking_token"].(string)
	s.app.Exec(`UPDATE orders SET admin_note = 'internal-secret-note'`)
	s.pay(t, token, "SECRET1234", 48000)

	forbidden := []string{"01755512345", "01912345678", "internal-secret-note", "customer_ip", "submitted_ip", "screenshot", "admin_note",
		"password", "token_hash", "198.51.100", "storage_key", "logo_key", "image_key", "updated_by"}
	for _, path := range []string{"/api/v1/store", "/api/v1/categories", "/api/v1/products", "/api/v1/products/miniket-rice-5kg", "/api/v1/orders/track/" + token} {
		body := string(s.app.Client().Get(path).Expect(http.StatusOK).Body)
		for _, f := range forbidden {
			if strings.Contains(body, f) {
				t.Errorf("%s exposes %q", path, f)
			}
		}
	}
	// The store's own contact number is public by design; the customer's is not.
	if body := string(s.app.Client().Get("/api/v1/orders/track/" + token).Body); !strings.Contains(body, "017****2345") {
		t.Fatal("masked phone expected")
	}
}

func TestProductionCookieAndHeaders(t *testing.T) {
	app := apptest.New(t, apptest.WithProduction())
	app.CreateAdmin("owner@example.com", "owner", "")
	c := app.Client()
	c.Origin = apptest.ProdOrigin
	res := c.Post("/api/v1/admin/auth/login", map[string]string{"login": "owner", "password": apptest.DefaultPassword}).Expect(http.StatusOK)
	cookie := res.Header.Get("Set-Cookie")
	for _, want := range []string{"__Host-admin_session=", "Path=/", "HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(cookie, want) {
			t.Errorf("production cookie %q missing %s", cookie, want)
		}
	}
	if strings.Contains(cookie, "Domain=") {
		t.Error("__Host- cookies must not set Domain")
	}
	if res.Header.Get("Strict-Transport-Security") == "" || res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("headers: %v", res.Header)
	}
	// The dev origin is not trusted in production and no CORS headers are sent.
	dev := app.Client()
	dev.Origin = "http://localhost:3000"
	dev.Post("/api/v1/admin/auth/login", map[string]string{"login": "owner", "password": apptest.DefaultPassword}).Expect(http.StatusForbidden)
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/products", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("no CORS in production")
	}
}

func TestBodyLimitsAndGenericErrors(t *testing.T) {
	app := apptest.New(t)
	big := `{"items":[{"product_id":1,"quantity":1}],"district":"` + strings.Repeat("x", 1<<20) + `"}`
	app.Client().Post("/api/v1/checkout/quote", big).Expect(http.StatusRequestEntityTooLarge)
	c := app.Client()
	c.Headers = map[string]string{"Idempotency-Key": uuid.NewString()}
	c.Post("/api/v1/orders", big).Expect(http.StatusRequestEntityTooLarge)

	res := app.Client().Get("/api/v1/nope").Expect(http.StatusNotFound)
	if res.ErrorCode() != "NOT_FOUND" || res.Map()["error"].(map[string]any)["request_id"] == "" {
		t.Fatalf("404 shape: %s", res.Body)
	}
	for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Content-Security-Policy", "Referrer-Policy"} {
		if res.Header.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
}

func TestPublicRateLimits(t *testing.T) {
	app := apptest.New(t, apptest.WithRateLimits())
	c := app.Client()
	tok := strings.Repeat("a", 43)
	for i := 0; i < 60; i++ {
		c.Get("/api/v1/orders/track/" + tok)
	}
	c.Get("/api/v1/orders/track/" + tok).Expect(http.StatusTooManyRequests)
	for i := 0; i < 5; i++ {
		c.Post("/api/v1/orders/"+tok+"/payment", apptest.NewMultipart().Done())
	}
	c.Post("/api/v1/orders/"+tok+"/payment", apptest.NewMultipart().Done()).Expect(http.StatusTooManyRequests)
	for i := 0; i < 10; i++ {
		c.Post("/api/v1/orders", map[string]any{})
	}
	c.Post("/api/v1/orders", map[string]any{}).Expect(http.StatusTooManyRequests)
	for i := 0; i < 60; i++ {
		c.Post("/api/v1/checkout/quote", map[string]any{})
	}
	c.Post("/api/v1/checkout/quote", map[string]any{}).Expect(http.StatusTooManyRequests)
}
