package auth_test

import (
	"net/http"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

func TestLoginWithEmailOrUsername(t *testing.T) {
	app := apptest.New(t)
	app.CreateAdmin("owner@example.com", "owner", "")

	c := app.Client()
	res := c.Login("  OWNER@Example.com ", apptest.DefaultPassword).Expect(http.StatusOK)
	d := res.Data()
	if d["csrf_token"] == "" || d["admin"].(map[string]any)["username"] != "owner" {
		t.Fatalf("login body: %s", res.Body)
	}
	if _, has := d["admin"].(map[string]any)["password_hash"]; has {
		t.Fatal("password hash leaked")
	}
	if c.Cookie == nil || !c.Cookie.HttpOnly || c.Cookie.SameSite != http.SameSiteLaxMode || c.Cookie.Path != "/" {
		t.Fatalf("cookie flags: %+v", c.Cookie)
	}
	me := c.Get("/api/v1/admin/auth/me").Expect(http.StatusOK).Data()
	if me["csrf_token"] != d["csrf_token"] {
		t.Fatal("me must return the same CSRF token")
	}

	app.Client().Login("Owner", apptest.DefaultPassword).Expect(http.StatusOK)
	if n := app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'auth.login'`); n != 2 {
		t.Fatalf("auth.login audit rows = %d", n)
	}
	if n := app.QueryInt(`SELECT count(*) FROM admin_sessions`); n != 2 {
		t.Fatalf("sessions = %d", n)
	}
}

func TestLoginWrongPasswordAndUnknownUser(t *testing.T) {
	app := apptest.New(t)
	app.CreateAdmin("owner@example.com", "owner", "")

	wrong := app.Client().Login("owner", "not-the-password").Expect(http.StatusUnauthorized)
	unknown := app.Client().Login("nobody", "whatever-password").Expect(http.StatusUnauthorized)
	if wrong.ErrorCode() != "INVALID_CREDENTIALS" || unknown.ErrorCode() != "INVALID_CREDENTIALS" {
		t.Fatal("wrong password and unknown user must look identical")
	}
	if n := app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action = 'auth.login_failed'`); n != 2 {
		t.Fatalf("auth.login_failed rows = %d", n)
	}
	if n := app.QueryInt(`SELECT failed_login_attempts FROM admin_users WHERE username = 'owner'`); n != 1 {
		t.Fatalf("failed attempts = %d", n)
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	app := apptest.New(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	c := app.Client()
	for i := 1; i <= 4; i++ {
		c.Login("owner", "bad-password-123").Expect(http.StatusUnauthorized)
	}
	if res := c.Login("owner", "bad-password-123"); res.Code != http.StatusTooManyRequests || res.ErrorCode() != "ACCOUNT_LOCKED" {
		t.Fatalf("5th failure: %d %s", res.Code, res.Body)
	}
	// Even the correct password is refused while locked.
	if res := c.Login("owner", apptest.DefaultPassword); res.ErrorCode() != "ACCOUNT_LOCKED" {
		t.Fatalf("locked account accepted login: %s", res.Body)
	}
	// After the lock expires the correct password works and resets the state.
	app.Exec(`UPDATE admin_users SET locked_until = now() - interval '1 second'`)
	c.Login("owner", apptest.DefaultPassword).Expect(http.StatusOK)
	if n := app.QueryInt(`SELECT count(*) FROM admin_users WHERE failed_login_attempts = 0 AND locked_until IS NULL`); n != 1 {
		t.Fatal("successful login must reset failures and lock")
	}
}

func TestInactiveAdminCannotLogin(t *testing.T) {
	app := apptest.New(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	app.Exec(`UPDATE admin_users SET is_active = false`)
	app.Client().Login("owner", apptest.DefaultPassword).Expect(http.StatusUnauthorized)
}

func TestLogoutInvalidatesSession(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	cookie := c.Cookie
	c.Post("/api/v1/admin/auth/logout", nil).Expect(http.StatusNoContent)
	if c.Cookie != nil {
		t.Fatal("logout must clear the cookie")
	}
	c.Cookie = cookie // replay the old cookie
	c.Get("/api/v1/admin/auth/me").Expect(http.StatusUnauthorized)
}

func TestExpiredAndIdleSessions(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	c.Get("/api/v1/admin/auth/me").Expect(http.StatusOK)

	app.Exec(`UPDATE admin_sessions SET expires_at = now() - interval '1 minute'`)
	c.Get("/api/v1/admin/auth/me").Expect(http.StatusUnauthorized)

	c2 := app.Client()
	c2.Login("owner", apptest.DefaultPassword).Expect(http.StatusOK)
	app.Exec(`UPDATE admin_sessions SET last_seen_at = now() - interval '13 hours' WHERE revoked_at IS NULL AND expires_at > now()`)
	c2.Get("/api/v1/admin/auth/me").Expect(http.StatusUnauthorized)
}

func TestNoSessionIs401(t *testing.T) {
	app := apptest.New(t)
	app.Client().Get("/api/v1/admin/products").Expect(http.StatusUnauthorized)
	c := app.Client()
	c.Headers = map[string]string{"Cookie": "admin_session=garbage"}
	c.Get("/api/v1/admin/auth/me").Expect(http.StatusUnauthorized)
}

func TestCSRFProtection(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	body := map[string]any{"name": "Grocery"}

	token := c.CSRFToken
	c.CSRFToken = ""
	if res := c.Post("/api/v1/admin/categories", body); res.Code != http.StatusForbidden || res.ErrorCode() != "CSRF_FAILED" {
		t.Fatalf("missing CSRF: %d %s", res.Code, res.Body)
	}
	c.CSRFToken = "wrong-token"
	c.Post("/api/v1/admin/categories", body).Expect(http.StatusForbidden)

	c.CSRFToken = token
	c.Origin = "https://evil.example.com"
	c.Post("/api/v1/admin/categories", body).Expect(http.StatusForbidden)
	c.Origin = ""
	c.Post("/api/v1/admin/categories", body).Expect(http.StatusForbidden)

	c.Origin = apptest.Origin
	c.Post("/api/v1/admin/categories", body).Expect(http.StatusCreated)
	// GET does not need the token.
	c.CSRFToken = ""
	c.Get("/api/v1/admin/categories").Expect(http.StatusOK)
}

func TestLoginRequiresAllowedOrigin(t *testing.T) {
	app := apptest.New(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	c := app.Client()
	c.Origin = "https://evil.example.com"
	c.Login("owner", apptest.DefaultPassword).Expect(http.StatusForbidden)
}

func TestLoginRateLimit(t *testing.T) {
	app := apptest.New(t, apptest.WithRateLimits())
	c := app.Client()
	for i := 0; i < 5; i++ {
		c.Login("nobody", "whatever-password")
	}
	if res := c.Login("nobody", "whatever-password"); res.Code != http.StatusTooManyRequests || res.ErrorCode() != "RATE_LIMITED" {
		t.Fatalf("6th login in a minute: %d %s", res.Code, res.Body)
	}
	other := app.Client()
	other.IP = "198.51.100.99"
	other.Login("nobody", "whatever-password").Expect(http.StatusUnauthorized)
}
