package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// seed-remote adds the demo catalog (the same categories, products and
// placeholder pictures as `seed`) to a RUNNING shop through its public admin
// API, logged in as a real admin. Unlike `seed` it never touches the database
// or the disk directly, so pictures are stored by the server that serves them
// (for example a Render deployment behind Vercel). It only adds what is
// missing: categories and products are matched by name, so running it twice
// is safe. Store settings are left alone (the owner sets their own numbers).
//
// With refreshImages, demo categories and products that already exist get a
// fresh picture (new one uploaded first, then the old ones deleted). This is
// for hosts with an ephemeral disk (Render free) that lose uploaded files.

// remoteSummary counts what seedRemote did.
type remoteSummary struct {
	CategoriesCreated, CategoriesExisting int
	ProductsCreated, ProductsExisting     int
	ImagesRefreshed                       int
}

type remoteClient struct {
	base   string // site origin, e.g. https://sustshop.vercel.app
	http   *http.Client
	csrf   string
	logOut io.Writer
}

// remoteAPIError is the API's {"error": {...}} envelope.
type remoteAPIError struct {
	Status  int
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields"`
}

func (e *remoteAPIError) Error() string {
	msg := fmt.Sprintf("HTTP %d %s: %s", e.Status, e.Code, e.Message)
	if len(e.Fields) > 0 {
		msg += fmt.Sprintf(" %v", e.Fields)
	}
	return msg
}

// parseSiteURL accepts an https origin, or http only for localhost (a
// password must never cross the internet in clear text).
func parseSiteURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return "", fmt.Errorf("--site must be the shop's address, like https://sustshop.vercel.app (got %q)", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		host := u.Hostname()
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("--site must use https:// (http is allowed only for localhost)")
		}
	default:
		return "", fmt.Errorf("--site must start with https:// (got %q)", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func newRemoteClient(site string, out io.Writer) (*remoteClient, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	// A free Render service can take about a minute to wake up.
	return &remoteClient{base: site, http: &http.Client{Jar: jar, Timeout: 2 * time.Minute}, logOut: out}, nil
}

// do sends one request. body is either nil, a JSON-able value, or a
// *multipartBody. The response "data" field is decoded into out (if non-nil).
func (c *remoteClient) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case *multipartBody:
		rd, contentType = &b.buf, b.contentType
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return err
		}
		rd, contentType = bytes.NewReader(data), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", c.base)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("%s %s: read response: %w", method, path, err)
	}
	if resp.StatusCode >= 300 {
		var env struct {
			Error *remoteAPIError `json:"error"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Error != nil {
			env.Error.Status = resp.StatusCode
			return fmt.Errorf("%s %s: %w", method, path, env.Error)
		}
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 200 {
			snippet = snippet[:200] + "…"
		}
		return fmt.Errorf("%s %s: HTTP %d: %s", method, path, resp.StatusCode, snippet)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Data) == 0 {
		return fmt.Errorf("%s %s: unexpected response (is --site the shop's website address?)", method, path)
	}
	return json.Unmarshal(env.Data, out)
}

type multipartBody struct {
	buf         bytes.Buffer
	contentType string
}

func newImageUpload(field, filename string, png []byte, fields map[string]string) (*multipartBody, error) {
	b := &multipartBody{}
	w := multipart.NewWriter(&b.buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return nil, err
		}
	}
	fw, err := w.CreateFormFile(field, filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(png); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	b.contentType = w.FormDataContentType()
	return b, nil
}

// wake polls the health endpoint until the API answers (free hosts sleep).
func (c *remoteClient) wake(ctx context.Context) error {
	deadline := time.Now().Add(3 * time.Minute)
	for attempt := 1; ; attempt++ {
		err := c.do(ctx, http.MethodGet, "/api/v1/health", nil, nil)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return fmt.Errorf("the shop API did not answer: %w", err)
		}
		if attempt == 1 {
			fmt.Fprintln(c.logOut, "waiting for the API to wake up (free servers sleep; this can take a minute)…")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}

func (c *remoteClient) login(ctx context.Context, username, password string) error {
	var sess struct {
		CSRFToken string `json:"csrf_token"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/admin/auth/login",
		map[string]string{"login": username, "password": password}, &sess)
	if err != nil {
		var apiErr *remoteAPIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden {
			return fmt.Errorf("%w\nhint: PUBLIC_SITE_URL on the API server must be exactly %s", err, c.base)
		}
		return err
	}
	if sess.CSRFToken == "" {
		return errors.New("login succeeded but no CSRF token was returned")
	}
	c.csrf = sess.CSRFToken
	return nil
}

func (c *remoteClient) logout(ctx context.Context) {
	_ = c.do(ctx, http.MethodPost, "/api/v1/admin/auth/logout", nil, nil)
}

type remoteCategory struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
}

type remoteProduct struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// productIDs maps product name → id for every product the admin list returns.
func (c *remoteClient) productIDs(ctx context.Context) (map[string]int64, error) {
	ids := map[string]int64{}
	for page := 1; ; page++ {
		var list []remoteProduct
		// The list response also carries "meta"; a short page means we are done.
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/admin/products?page=%d&page_size=100", page), nil, &list); err != nil {
			return nil, err
		}
		for _, p := range list {
			if _, dup := ids[p.Name]; !dup {
				ids[p.Name] = p.ID
			}
		}
		if len(list) < 100 {
			return ids, nil
		}
	}
}

func (c *remoteClient) uploadCategoryImage(ctx context.Context, id int64, label string) error {
	png, err := placeholderPNG(label)
	if err != nil {
		return err
	}
	body, err := newImageUpload("image", "category.png", png, nil)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v1/admin/categories/%d/image", id), body, nil)
}

func (c *remoteClient) uploadProductImage(ctx context.Context, id int64, label, alt string) error {
	png, err := placeholderPNG(label)
	if err != nil {
		return err
	}
	body, err := newImageUpload("images", "product.png", png, map[string]string{"alt_text": alt})
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/api/v1/admin/products/%d/images", id), body, nil)
}

// refreshProductImage uploads a new picture, then deletes the old ones, so
// the product is never left without an image.
func (c *remoteClient) refreshProductImage(ctx context.Context, id int64, label, alt string) error {
	var before struct {
		Images []struct {
			ID int64 `json:"id"`
		} `json:"images"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/admin/products/%d", id), nil, &before); err != nil {
		return err
	}
	if err := c.uploadProductImage(ctx, id, label, alt); err != nil {
		return err
	}
	for _, img := range before.Images {
		if err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/v1/admin/products/%d/images/%d", id, img.ID), nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func seedRemote(ctx context.Context, site, username, password string, refreshImages bool, out io.Writer) (remoteSummary, error) {
	var sum remoteSummary
	c, err := newRemoteClient(site, out)
	if err != nil {
		return sum, err
	}
	if err := c.wake(ctx); err != nil {
		return sum, err
	}
	if err := c.login(ctx, username, password); err != nil {
		return sum, err
	}
	defer c.logout(context.WithoutCancel(ctx))
	fmt.Fprintf(out, "logged in to %s as %s\n", site, username)

	var cats []remoteCategory
	if err := c.do(ctx, http.MethodGet, "/api/v1/admin/categories", nil, &cats); err != nil {
		return sum, err
	}
	ids := map[string]int64{}
	for _, cat := range cats {
		ids[cat.Name] = cat.ID
	}

	ensureCategory := func(name string, parentID *int64, desc *string, sort int, withImage bool) (int64, error) {
		if id, ok := ids[name]; ok {
			sum.CategoriesExisting++
			if refreshImages && withImage {
				// Uploading a category image replaces the old one.
				if err := c.uploadCategoryImage(ctx, id, name); err != nil {
					return 0, fmt.Errorf("category %q image: %w", name, err)
				}
				sum.ImagesRefreshed++
			}
			return id, nil
		}
		var created remoteCategory
		req := map[string]any{"name": name, "parent_id": parentID, "description": desc, "sort_order": sort}
		if err := c.do(ctx, http.MethodPost, "/api/v1/admin/categories", req, &created); err != nil {
			return 0, fmt.Errorf("category %q: %w", name, err)
		}
		if withImage {
			if err := c.uploadCategoryImage(ctx, created.ID, name); err != nil {
				return 0, fmt.Errorf("category %q image: %w", name, err)
			}
		}
		ids[name] = created.ID
		sum.CategoriesCreated++
		fmt.Fprintf(out, "  + category %s\n", name)
		return created.ID, nil
	}

	for i, sc := range seedCategories {
		parent, err := ensureCategory(sc.Name, nil, ptr(sc.Description), i, true)
		if err != nil {
			return sum, err
		}
		for j, child := range sc.Children {
			if _, err := ensureCategory(child, &parent, nil, j, false); err != nil {
				return sum, err
			}
		}
	}

	existing, err := c.productIDs(ctx)
	if err != nil {
		return sum, err
	}
	for _, p := range seedProducts {
		if id, ok := existing[p.Name]; ok {
			sum.ProductsExisting++
			if refreshImages {
				if err := c.refreshProductImage(ctx, id, p.Label, p.Name); err != nil {
					return sum, fmt.Errorf("product %q image: %w", p.Name, err)
				}
				sum.ImagesRefreshed++
				fmt.Fprintf(out, "  ~ new picture for %s\n", p.Name)
			}
			continue
		}
		req := map[string]any{
			"category_id":         ids[p.Category],
			"name":                p.Name,
			"short_description":   p.Short,
			"description":         p.Short + ".\n\nDelivered across Bangladesh. Pay with bKash or Nagad.",
			"regular_price_paisa": p.Regular * 100, // taka → paisa
			"stock_quantity":      p.Stock,
			"is_featured":         p.Featured,
		}
		if p.Sale > 0 {
			req["sale_price_paisa"] = p.Sale * 100
		}
		var created remoteProduct
		if err := c.do(ctx, http.MethodPost, "/api/v1/admin/products", req, &created); err != nil {
			return sum, fmt.Errorf("product %q: %w", p.Name, err)
		}
		if err := c.uploadProductImage(ctx, created.ID, p.Label, p.Name); err != nil {
			return sum, fmt.Errorf("product %q image: %w", p.Name, err)
		}
		existing[p.Name] = created.ID
		sum.ProductsCreated++
		fmt.Fprintf(out, "  + product %s\n", p.Name)
	}
	return sum, nil
}

// readPasswordOnce reads one password without echo on a terminal, or one
// line when stdin is piped.
func readPasswordOnce(in *os.File, out io.Writer) (string, error) {
	fd := int(in.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(out, "Admin password: ")
		p, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		return string(p), err
	}
	sc := bufio.NewScanner(in)
	if !sc.Scan() {
		return "", errors.New("stdin is not a terminal: provide the password on one line")
	}
	return strings.TrimRight(sc.Text(), "\r"), nil
}

func runSeedRemote(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("seed-remote", flag.ContinueOnError)
	site := fs.String("site", "", "the shop's website address, e.g. https://sustshop.vercel.app (required)")
	username := fs.String("username", "", "admin username or email (required)")
	refresh := fs.Bool("refresh-images", false, "also upload fresh pictures for demo categories/products that already exist")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *username == "" || *site == "" || fs.NArg() > 0 {
		return errors.New("usage: admin seed-remote --site https://your-shop.vercel.app --username owner [--refresh-images]")
	}
	origin, err := parseSiteURL(*site)
	if err != nil {
		return err
	}
	pw, err := readPasswordOnce(os.Stdin, os.Stderr)
	if err != nil {
		return err
	}
	sum, err := seedRemote(ctx, origin, *username, pw, *refresh, os.Stdout)
	if err != nil {
		return err
	}
	fmt.Printf("done: %d categories and %d products added (%d categories and %d products were already there)\n",
		sum.CategoriesCreated, sum.ProductsCreated, sum.CategoriesExisting, sum.ProductsExisting)
	if *refresh {
		fmt.Printf("      %d pictures refreshed\n", sum.ImagesRefreshed)
	}
	return nil
}
