// Package apptest runs the real router against a fresh test database so tests
// exercise the full HTTP stack (middleware, auth, CSRF, handlers, SQL).
package apptest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/server"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil"
)

// Origin is the allowed site origin used by test clients.
const Origin = "http://localhost:3000"

// DefaultPassword is used by CreateAdmin when no password is given.
const DefaultPassword = "correct-horse-battery"

// App is a running test application.
type App struct {
	T       testing.TB
	Pool    *pgxpool.Pool
	Store   *storage.Local
	Config  *config.Config
	Handler http.Handler
}

// Option customizes the app.
type Option func(*server.Deps)

// WithRateLimits enables the real rate limiters (off by default in tests).
func WithRateLimits() Option { return func(d *server.Deps) { d.DisableRateLimits = false } }

// ProdOrigin is the site origin used by WithProduction.
const ProdOrigin = "https://shop.example.com"

// WithProduction runs the router with production settings (Secure __Host- cookie, no CORS, HSTS).
func WithProduction() Option {
	return func(d *server.Deps) {
		d.Config.Env = config.EnvProduction
		d.Config.PublicSiteURL = ProdOrigin
	}
}

// New starts an app on a fresh database.
func New(t testing.TB, opts ...Option) *App {
	t.Helper()
	cfg, err := config.LoadFrom(func(k string) string {
		return map[string]string{
			"APP_ENV":         "test",
			"CSRF_SECRET":     "test-csrf-secret-0123456789abcdef0123456789",
			"PUBLIC_SITE_URL": Origin,
			"DATABASE_URL":    "postgres://unused",
		}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	pool := testutil.NewPool(t)
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deps := server.Deps{Config: cfg, Pool: pool, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Storage: store, DisableRateLimits: true}
	for _, o := range opts {
		o(&deps)
	}
	return &App{T: t, Pool: pool, Store: store, Config: cfg, Handler: server.New(deps)}
}

// Exec runs SQL directly (test setup).
func (a *App) Exec(sql string, args ...any) {
	a.T.Helper()
	if _, err := a.Pool.Exec(context.Background(), sql, args...); err != nil {
		a.T.Fatalf("exec %q: %v", sql, err)
	}
}

// QueryInt returns a single integer.
func (a *App) QueryInt(sql string, args ...any) int64 {
	a.T.Helper()
	var n int64
	if err := a.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		a.T.Fatalf("query %q: %v", sql, err)
	}
	return n
}

// CreateAdmin inserts an admin user directly and returns its id.
func (a *App) CreateAdmin(email, username, password string) int64 {
	a.T.Helper()
	if password == "" {
		password = DefaultPassword
	}
	h, err := security.HashPassword(password)
	if err != nil {
		a.T.Fatal(err)
	}
	return a.QueryInt(`INSERT INTO admin_users (email, username, full_name, password_hash) VALUES ($1, $2, 'Test Admin', $3) RETURNING id`,
		email, username, h)
}

// Response is a recorded response.
type Response struct {
	Code   int
	Header http.Header
	Body   []byte
	t      testing.TB
}

// JSON decodes the body into v.
func (r *Response) JSON(v any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		r.t.Fatalf("decode %s: %v", r.Body, err)
	}
}

// Map decodes the body into a generic map.
func (r *Response) Map() map[string]any {
	var m map[string]any
	r.JSON(&m)
	return m
}

// Data returns body["data"] as a map.
func (r *Response) Data() map[string]any {
	r.t.Helper()
	d, ok := r.Map()["data"].(map[string]any)
	if !ok {
		r.t.Fatalf("data is not an object: %s", r.Body)
	}
	return d
}

// List returns body["data"] as a slice of maps.
func (r *Response) List() []map[string]any {
	r.t.Helper()
	raw, ok := r.Map()["data"].([]any)
	if !ok {
		r.t.Fatalf("data is not an array: %s", r.Body)
	}
	out := make([]map[string]any, len(raw))
	for i, v := range raw {
		out[i], _ = v.(map[string]any)
	}
	return out
}

// ErrorCode returns body.error.code.
func (r *Response) ErrorCode() string {
	e, _ := r.Map()["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

// ErrorFields returns body.error.fields.
func (r *Response) ErrorFields() map[string]any {
	e, _ := r.Map()["error"].(map[string]any)
	f, _ := e["fields"].(map[string]any)
	return f
}

// Expect fails the test when the status differs.
func (r *Response) Expect(code int) *Response {
	r.t.Helper()
	if r.Code != code {
		r.t.Fatalf("status = %d, want %d; body: %s", r.Code, code, r.Body)
	}
	return r
}

// Client sends requests with optional session cookie and CSRF token.
type Client struct {
	app       *App
	Cookie    *http.Cookie
	CSRFToken string
	Origin    string
	IP        string
	Headers   map[string]string
}

// Client returns an anonymous client.
func (a *App) Client() *Client {
	return &Client{app: a, Origin: Origin, IP: "198.51.100.10"}
}

// Request sends a request. body may be nil, a []byte/string (raw JSON), or any value (JSON-encoded).
func (c *Client) Request(method, path string, body any) *Response {
	c.app.T.Helper()
	var rd io.Reader
	ct := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		rd, ct = bytes.NewReader(b), "application/json"
	case string:
		rd, ct = strings.NewReader(b), "application/json"
	case *Multipart:
		rd, ct = bytes.NewReader(b.buf.Bytes()), b.contentType
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.app.T.Fatal(err)
		}
		rd, ct = bytes.NewReader(raw), "application/json"
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = c.IP + ":40000"
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if c.Origin != "" {
		req.Header.Set("Origin", c.Origin)
	}
	if c.Cookie != nil {
		req.AddCookie(c.Cookie)
	}
	if c.CSRFToken != "" {
		req.Header.Set("X-CSRF-Token", c.CSRFToken)
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(rec, req)
	res := rec.Result()
	for _, ck := range res.Cookies() {
		if ck.Name == "admin_session" {
			if ck.MaxAge < 0 || ck.Value == "" {
				c.Cookie = nil
			} else {
				c.Cookie = ck
			}
		}
	}
	return &Response{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes(), t: c.app.T}
}

// Get is Request(GET).
func (c *Client) Get(path string) *Response { return c.Request(http.MethodGet, path, nil) }

// Post is Request(POST).
func (c *Client) Post(path string, body any) *Response { return c.Request(http.MethodPost, path, body) }

// Put is Request(PUT).
func (c *Client) Put(path string, body any) *Response { return c.Request(http.MethodPut, path, body) }

// Patch is Request(PATCH).
func (c *Client) Patch(path string, body any) *Response {
	return c.Request(http.MethodPatch, path, body)
}

// Delete is Request(DELETE).
func (c *Client) Delete(path string) *Response { return c.Request(http.MethodDelete, path, nil) }

// Login logs in and stores the cookie and CSRF token on the client.
func (c *Client) Login(login, password string) *Response {
	c.app.T.Helper()
	res := c.Post("/api/v1/admin/auth/login", map[string]string{"login": login, "password": password})
	if res.Code == http.StatusOK {
		c.CSRFToken, _ = res.Data()["csrf_token"].(string)
	}
	return res
}

// Admin creates an admin and returns a logged-in client.
func (a *App) Admin() *Client {
	a.T.Helper()
	a.CreateAdmin("owner@example.com", "owner", "")
	c := a.Client()
	c.Login("owner@example.com", DefaultPassword).Expect(http.StatusOK)
	return c
}

// Multipart builds a multipart/form-data body.
type Multipart struct {
	buf         bytes.Buffer
	w           *multipart.Writer
	contentType string
}

// NewMultipart starts a multipart body.
func NewMultipart() *Multipart {
	m := &Multipart{}
	m.w = multipart.NewWriter(&m.buf)
	m.contentType = m.w.FormDataContentType()
	return m
}

// File adds a file part.
func (m *Multipart) File(field, filename string, data []byte) *Multipart {
	fw, err := m.w.CreateFormFile(field, filename)
	if err == nil {
		_, _ = fw.Write(data)
	}
	return m
}

// Field adds a text part.
func (m *Multipart) Field(name, value string) *Multipart {
	_ = m.w.WriteField(name, value)
	return m
}

// Done closes the writer; call before sending.
func (m *Multipart) Done() *Multipart {
	_ = m.w.Close()
	return m
}
