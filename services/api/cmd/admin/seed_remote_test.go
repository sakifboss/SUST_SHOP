package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/server"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

func TestParseSiteURL(t *testing.T) {
	ok := map[string]string{
		"https://sustshop.vercel.app":   "https://sustshop.vercel.app",
		" https://sustshop.vercel.app/": "https://sustshop.vercel.app",
		"http://localhost:3000":         "http://localhost:3000",
		"http://127.0.0.1:8080":         "http://127.0.0.1:8080",
	}
	for in, want := range ok {
		if got, err := parseSiteURL(in); err != nil || got != want {
			t.Errorf("parseSiteURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "sustshop.vercel.app", "http://sustshop.vercel.app", "ftp://x.com", "https://x.com/admin", "https://x.com?a=1"} {
		if _, err := parseSiteURL(in); err == nil {
			t.Errorf("parseSiteURL(%q) should fail", in)
		}
	}
}

// remoteApp serves the real router on a real port whose origin is the
// allowed site origin, as Vercel → Render does in the free demo deploy.
func remoteApp(t *testing.T) (*apptest.App, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	site := "http://" + l.Addr().String()
	app := apptest.New(t, func(d *server.Deps) { d.Config.PublicSiteURL = site })
	srv := httptest.NewUnstartedServer(app.Handler)
	srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	return app, site
}

func TestSeedRemoteAddsCatalogOnceThroughAdminAPI(t *testing.T) {
	app, site := remoteApp(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	// The owner already made one of the demo categories by hand: it is reused.
	app.Exec(`INSERT INTO categories (name, slug) VALUES ('Electronics', 'electronics')`)

	ctx := context.Background()
	sum, err := seedRemote(ctx, site, "owner", apptest.DefaultPassword, false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	wantCats := 0
	for _, c := range seedCategories {
		wantCats += 1 + len(c.Children)
	}
	if sum.CategoriesCreated != wantCats-1 || sum.CategoriesExisting != 1 || sum.ProductsCreated != len(seedProducts) {
		t.Fatalf("first run: %+v", sum)
	}
	if n := app.QueryInt(`SELECT count(*) FROM categories`); n != int64(wantCats) {
		t.Fatalf("categories = %d, want %d", n, wantCats)
	}
	if n := app.QueryInt(`SELECT count(*) FROM products`); n != int64(len(seedProducts)) {
		t.Fatalf("products = %d", n)
	}
	// Every product has exactly one picture, stored by the server, and money is paisa.
	if n := app.QueryInt(`SELECT count(*) FROM products p WHERE (SELECT count(*) FROM product_images i WHERE i.product_id = p.id) <> 1`); n != 0 {
		t.Fatalf("%d products without exactly one image", n)
	}
	if n := app.QueryInt(`SELECT regular_price_paisa FROM products WHERE name = 'Miniket Rice 5kg'`); n != 45000 {
		t.Fatalf("rice price = %d paisa, want 45000", n)
	}
	// Stock went through the normal create path (an initial stock movement).
	if n := app.QueryInt(`SELECT stock_quantity FROM products WHERE name = 'Wireless Earbuds'`); n != 15 {
		t.Fatalf("earbuds stock = %d", n)
	}
	// The public shop now lists them.
	list := app.Client().Get("/api/v1/products?page_size=100").Expect(http.StatusOK).List()
	if len(list) == 0 {
		t.Fatal("public product list is empty")
	}

	// Running it again adds nothing.
	sum, err = seedRemote(ctx, site, "owner", apptest.DefaultPassword, false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if sum.CategoriesCreated != 0 || sum.ProductsCreated != 0 || sum.ProductsExisting != len(seedProducts) {
		t.Fatalf("second run: %+v", sum)
	}
}

func TestSeedRemoteWrongPassword(t *testing.T) {
	app, site := remoteApp(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	_, err := seedRemote(context.Background(), site, "owner", "wrong-password-123", false, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if n := app.QueryInt(`SELECT count(*) FROM categories`); n != 0 {
		t.Fatalf("nothing may be created without login, got %d categories", n)
	}
}

func TestSeedRemoteWrongOriginHint(t *testing.T) {
	app, _ := remoteApp(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	// Serve the same app on another address: its origin is not PUBLIC_SITE_URL.
	other := httptest.NewServer(app.Handler)
	defer other.Close()
	_, err := seedRemote(context.Background(), other.URL, "owner", apptest.DefaultPassword, false, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "PUBLIC_SITE_URL") {
		t.Fatalf("err = %v", err)
	}
}

func TestSeedRemoteRefreshImagesReplacesPictures(t *testing.T) {
	app, site := remoteApp(t)
	app.CreateAdmin("owner@example.com", "owner", "")
	ctx := context.Background()
	if _, err := seedRemote(ctx, site, "owner", apptest.DefaultPassword, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	keysBefore := app.QueryInt(`SELECT count(DISTINCT storage_key) FROM product_images`)
	lastOldID := app.QueryInt(`SELECT max(id) FROM product_images`)

	sum, err := seedRemote(ctx, site, "owner", apptest.DefaultPassword, true, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if sum.ProductsCreated != 0 || sum.ImagesRefreshed != len(seedProducts)+len(seedCategories) {
		t.Fatalf("refresh run: %+v", sum)
	}
	// Still exactly one (primary) picture per product, and every one is new.
	if n := app.QueryInt(`SELECT count(*) FROM products p WHERE (SELECT count(*) FROM product_images i WHERE i.product_id = p.id AND i.sort_order = 0) <> 1
		OR (SELECT count(*) FROM product_images i WHERE i.product_id = p.id) <> 1`); n != 0 {
		t.Fatalf("%d products without exactly one primary image", n)
	}
	if n := app.QueryInt(`SELECT count(*) FROM product_images`); n != keysBefore {
		t.Fatalf("images = %d, want %d", n, keysBefore)
	}
	if n := app.QueryInt(`SELECT count(*) FROM product_images WHERE id <= $1`, lastOldID); n != 0 {
		t.Fatalf("%d old pictures survived the refresh", n)
	}
}
