package settings_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

func validSettings() map[string]any {
	return map[string]any{
		"business_name":                       "Rahim Store",
		"contact_phone":                       "+880 1712-345678",
		"whatsapp_number":                     "01712345678",
		"address":                             "House 1, Road 2, Dhaka",
		"delivery_charge_inside_dhaka_paisa":  6000,
		"delivery_charge_outside_dhaka_paisa": 12000,
		"bkash_enabled":                       true,
		"bkash_number":                        "01812345678",
		"bkash_account_type":                  "PERSONAL",
		"nagad_enabled":                       false,
		"nagad_number":                        "",
		"payment_instructions":                "Use Send Money and write your order number as reference.",
		"payment_window_hours":                24,
		"store_open":                          true,
	}
}

func TestSettingsUpdateAndPublicStore(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()

	got := c.Put("/api/v1/admin/settings", validSettings()).Expect(http.StatusOK).Data()
	if got["contact_phone"] != "01712345678" || got["whatsapp_number"] != "8801712345678" || got["nagad_number"] != nil {
		t.Fatalf("normalization: %v", got)
	}

	pub := app.Client().Get("/api/v1/store").Expect(http.StatusOK).Data()
	methods := pub["payment_methods"].([]any)
	if len(methods) != 1 || methods[0].(map[string]any)["method"] != "BKASH" || methods[0].(map[string]any)["number"] != "01812345678" {
		t.Fatalf("methods: %v", methods)
	}
	for _, k := range []string{"updated_at", "updated_by", "bkash_enabled", "nagad_number", "logo_key"} {
		if _, has := pub[k]; has {
			t.Fatalf("public store leaks %q", k)
		}
	}
	if n := app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'settings.update'`); n != 1 {
		t.Fatal("audit missing")
	}
}

func TestSettingsValidation(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	bad := validSettings()
	bad["business_name"] = " "
	bad["whatsapp_number"] = "12345"
	bad["nagad_enabled"] = true
	bad["payment_window_hours"] = 0
	bad["bkash_account_type"] = "SAVINGS"
	f := c.Put("/api/v1/admin/settings", bad).Expect(http.StatusUnprocessableEntity).ErrorFields()
	for k, want := range map[string]string{"business_name": "required", "whatsapp_number": "invalid_bd_phone",
		"nagad_number": "required", "nagad_account_type": "required", "payment_window_hours": "too_small", "bkash_account_type": "invalid_choice"} {
		if f[k] != want {
			t.Errorf("%s = %v, want %s (all %v)", k, f[k], want, f)
		}
	}
	missing := validSettings()
	delete(missing, "delivery_charge_inside_dhaka_paisa")
	if f := c.Put("/api/v1/admin/settings", missing).Expect(http.StatusUnprocessableEntity).ErrorFields(); f["delivery_charge_inside_dhaka_paisa"] != "required" {
		t.Fatalf("fields: %v", f)
	}
}

func TestLogoUpload(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	got := c.Post("/api/v1/admin/settings/logo", apptest.NewMultipart().File("image", "logo.png", buf.Bytes()).Done()).Expect(http.StatusOK).Data()
	logo := got["logo_url"].(string)
	if !strings.HasPrefix(logo, "/uploads/logo/") {
		t.Fatalf("logo_url = %s", logo)
	}
	app.Client().Get(logo).Expect(http.StatusOK)
	// Replacing the logo removes the old file.
	got2 := c.Post("/api/v1/admin/settings/logo", apptest.NewMultipart().File("image", "logo.png", buf.Bytes()).Done()).Expect(http.StatusOK).Data()
	if got2["logo_url"] == logo {
		t.Fatal("new logo expected")
	}
	app.Client().Get(logo).Expect(http.StatusNotFound)
	// Missing file → 422.
	c.Post("/api/v1/admin/settings/logo", apptest.NewMultipart().Field("x", "y").Done()).Expect(http.StatusUnprocessableEntity)
}

func TestAdminSettingsRequireAuth(t *testing.T) {
	app := apptest.New(t)
	app.Client().Get("/api/v1/admin/settings").Expect(http.StatusUnauthorized)
	app.Client().Put("/api/v1/admin/settings", validSettings()).Expect(http.StatusUnauthorized)
}
