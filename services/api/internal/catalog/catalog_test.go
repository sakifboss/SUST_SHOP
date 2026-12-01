package catalog_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/testutil/apptest"
)

func createCategory(t *testing.T, c *apptest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Post("/api/v1/admin/categories", body).Expect(http.StatusCreated).Data()
}

func createProduct(t *testing.T, c *apptest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Post("/api/v1/admin/products", body).Expect(http.StatusCreated).Data()
}

func id(m map[string]any) int64 { return int64(m["id"].(float64)) }

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCategoryCRUDAndDepth(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()

	grocery := createCategory(t, c, map[string]any{"name": "Grocery & Food", "description": " Daily food "})
	if grocery["slug"] != "grocery-food" || grocery["description"] != "Daily food" || grocery["is_active"] != true {
		t.Fatalf("created: %v", grocery)
	}
	rice := createCategory(t, c, map[string]any{"name": "Rice", "parent_id": id(grocery)})
	if int64(rice["parent_id"].(float64)) != id(grocery) {
		t.Fatal("parent not set")
	}

	// Depth limit: a child cannot have children.
	res := c.Post("/api/v1/admin/categories", map[string]any{"name": "Miniket", "parent_id": id(rice)}).Expect(http.StatusUnprocessableEntity)
	if res.ErrorFields()["parent_id"] != "max_depth" {
		t.Fatalf("depth: %s", res.Body)
	}
	// A parent with children cannot become a child.
	other := createCategory(t, c, map[string]any{"name": "Fashion"})
	c.Put(fmt.Sprintf("/api/v1/admin/categories/%d", id(grocery)), map[string]any{"name": "Grocery", "parent_id": id(other)}).
		Expect(http.StatusUnprocessableEntity)
	// Self-parent is rejected.
	c.Put(fmt.Sprintf("/api/v1/admin/categories/%d", id(other)), map[string]any{"name": "Fashion", "parent_id": id(other)}).
		Expect(http.StatusUnprocessableEntity)

	// Slug conflict (explicit slug) → 409; auto slug gets a suffix.
	if res := c.Post("/api/v1/admin/categories", map[string]any{"name": "Groceries", "slug": "grocery-food"}); res.Code != http.StatusConflict || res.ErrorCode() != "SLUG_TAKEN" {
		t.Fatalf("slug conflict: %d %s", res.Code, res.Body)
	}
	dup := createCategory(t, c, map[string]any{"name": "Grocery & Food"})
	if dup["slug"] != "grocery-food-2" {
		t.Fatalf("auto slug = %v", dup["slug"])
	}
	// Bangla name → random slug.
	bn := createCategory(t, c, map[string]any{"name": "মুদি"})
	if s := bn["slug"].(string); !strings.HasPrefix(s, "c-") || len(s) != 8 {
		t.Fatalf("bangla slug = %s", s)
	}

	// Update keeps the slug when none is given.
	upd := c.Put(fmt.Sprintf("/api/v1/admin/categories/%d", id(other)), map[string]any{"name": "Fashion & Clothing", "sort_order": 3}).
		Expect(http.StatusOK).Data()
	if upd["slug"] != "fashion" || upd["name"] != "Fashion & Clothing" || upd["sort_order"].(float64) != 3 {
		t.Fatalf("update: %v", upd)
	}

	if list := c.Get("/api/v1/admin/categories").Expect(http.StatusOK).List(); len(list) != 5 {
		t.Fatalf("admin list len = %d", len(list))
	}
	if n := app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action LIKE 'category.%'`); n != 6 {
		t.Fatalf("category audit rows = %d", n)
	}
}

func TestCategoryDeleteRules(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	parent := createCategory(t, c, map[string]any{"name": "Electronics"})
	child := createCategory(t, c, map[string]any{"name": "Phones", "parent_id": id(parent)})
	p := createProduct(t, c, map[string]any{"category_id": id(child), "name": "Phone X", "regular_price_paisa": 1500000})

	if res := c.Delete(fmt.Sprintf("/api/v1/admin/categories/%d", id(parent))); res.Code != http.StatusConflict || res.ErrorCode() != "CATEGORY_HAS_CHILDREN" {
		t.Fatalf("delete parent: %d %s", res.Code, res.Body)
	}
	if res := c.Delete(fmt.Sprintf("/api/v1/admin/categories/%d", id(child))); res.Code != http.StatusConflict || res.ErrorCode() != "CATEGORY_HAS_PRODUCTS" {
		t.Fatalf("delete child: %d %s", res.Code, res.Body)
	}
	c.Delete(fmt.Sprintf("/api/v1/admin/products/%d", id(p))).Expect(http.StatusNoContent)
	c.Delete(fmt.Sprintf("/api/v1/admin/categories/%d", id(child))).Expect(http.StatusNoContent)
	c.Delete(fmt.Sprintf("/api/v1/admin/categories/%d", id(parent))).Expect(http.StatusNoContent)
	c.Delete(fmt.Sprintf("/api/v1/admin/categories/%d", id(parent))).Expect(http.StatusNotFound)
	// The slug is free again after a soft delete.
	createCategory(t, c, map[string]any{"name": "Electronics", "slug": "electronics"})
}

func TestInactiveCategoriesHiddenPublicly(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	pub := app.Client()
	food := createCategory(t, c, map[string]any{"name": "Food"})
	snacks := createCategory(t, c, map[string]any{"name": "Snacks", "parent_id": id(food)})
	createCategory(t, c, map[string]any{"name": "Hidden", "is_active": false})
	createProduct(t, c, map[string]any{"category_id": id(snacks), "name": "Chanachur", "regular_price_paisa": 5000, "stock_quantity": 3})

	tree := pub.Get("/api/v1/categories").Expect(http.StatusOK).List()
	if len(tree) != 1 || tree[0]["slug"] != "food" || len(tree[0]["children"].([]any)) != 1 {
		t.Fatalf("tree: %v", tree)
	}
	if _, has := tree[0]["id"]; has {
		t.Fatal("public categories must not expose internal ids")
	}
	pub.Get("/api/v1/categories/hidden").Expect(http.StatusNotFound)
	detail := pub.Get("/api/v1/categories/snacks").Expect(http.StatusOK).Data()
	if detail["parent"].(map[string]any)["slug"] != "food" {
		t.Fatalf("detail: %v", detail)
	}
	if n := len(pub.Get("/api/v1/products?category=food").Expect(http.StatusOK).List()); n != 1 {
		t.Fatalf("category filter must include children, got %d", n)
	}

	// Deactivating the parent hides the child category and its products.
	c.Put(fmt.Sprintf("/api/v1/admin/categories/%d", id(food)), map[string]any{"name": "Food", "is_active": false}).Expect(http.StatusOK)
	pub.Get("/api/v1/categories/snacks").Expect(http.StatusNotFound)
	if n := len(pub.Get("/api/v1/products").Expect(http.StatusOK).List()); n != 0 {
		t.Fatalf("products in inactive categories must be hidden, got %d", n)
	}
	pub.Get("/api/v1/products/chanachur").Expect(http.StatusNotFound)
	if len(pub.Get("/api/v1/categories").List()) != 0 {
		t.Fatal("tree should be empty")
	}
}

func TestProductCRUD(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	cat := createCategory(t, c, map[string]any{"name": "Grocery"})

	p := createProduct(t, c, map[string]any{
		"category_id": id(cat), "name": "Miniket Rice 5kg", "sku": "RICE-5", "regular_price_paisa": 45000,
		"sale_price_paisa": 42000, "stock_quantity": 20, "short_description": "Premium rice",
	})
	if p["slug"] != "miniket-rice-5kg" || p["stock_quantity"].(float64) != 20 || p["is_active"] != true {
		t.Fatalf("created: %v", p)
	}
	pid := id(p)
	if n := app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE product_id = $1 AND movement_type = 'INITIAL_STOCK' AND quantity_change = 20 AND stock_after = 20`, pid); n != 1 {
		t.Fatal("INITIAL_STOCK movement missing")
	}
	// No movement for zero stock.
	zero := createProduct(t, c, map[string]any{"category_id": id(cat), "name": "Empty", "regular_price_paisa": 100})
	if n := app.QueryInt(`SELECT count(*) FROM inventory_movements WHERE product_id = $1`, id(zero)); n != 0 {
		t.Fatal("no movement expected for zero stock")
	}

	// sale >= regular → 422.
	for _, sale := range []int{45000, 50000} {
		res := c.Post("/api/v1/admin/products", map[string]any{"category_id": id(cat), "name": "Bad", "regular_price_paisa": 45000, "sale_price_paisa": sale})
		res.Expect(http.StatusUnprocessableEntity)
		if res.ErrorFields()["sale_price_paisa"] != "must_be_less_than_regular" {
			t.Fatalf("fields: %s", res.Body)
		}
	}
	// Validation: unknown category, missing name, negative price, unknown field.
	res := c.Post("/api/v1/admin/products", map[string]any{"category_id": 999999, "name": " ", "regular_price_paisa": -1}).Expect(http.StatusUnprocessableEntity)
	if f := res.ErrorFields(); f["name"] != "required" || f["regular_price_paisa"] != "too_small" {
		t.Fatalf("fields: %v", f)
	}
	c.Post("/api/v1/admin/products", `{"category_id":1,"name":"x","regular_price_paisa":1,"price":1}`).Expect(http.StatusBadRequest)
	// Duplicate SKU → 409.
	if res := c.Post("/api/v1/admin/products", map[string]any{"category_id": id(cat), "name": "Other", "sku": "RICE-5", "regular_price_paisa": 100}); res.ErrorCode() != "SKU_TAKEN" {
		t.Fatalf("sku: %s", res.Body)
	}

	// Update: stock cannot change through PUT.
	path := fmt.Sprintf("/api/v1/admin/products/%d", pid)
	res = c.Put(path, map[string]any{"category_id": id(cat), "name": "Miniket Rice 5 kg", "regular_price_paisa": 46000, "stock_quantity": 99})
	if res.Expect(http.StatusUnprocessableEntity).ErrorFields()["stock_quantity"] != "use_stock_adjustment" {
		t.Fatalf("stock via PUT: %s", res.Body)
	}
	upd := c.Put(path, map[string]any{"category_id": id(cat), "name": "Miniket Rice 5 kg", "regular_price_paisa": 46000, "is_featured": true}).
		Expect(http.StatusOK).Data()
	if upd["slug"] != "miniket-rice-5kg" || upd["sale_price_paisa"] != nil || upd["stock_quantity"].(float64) != 20 || upd["is_featured"] != true {
		t.Fatalf("update: %v", upd)
	}

	// Archive hides it publicly and blocks updates.
	pub := app.Client()
	pub.Get("/api/v1/products/miniket-rice-5kg").Expect(http.StatusOK)
	c.Delete(path).Expect(http.StatusNoContent)
	pub.Get("/api/v1/products/miniket-rice-5kg").Expect(http.StatusNotFound)
	c.Put(path, map[string]any{"category_id": id(cat), "name": "X", "regular_price_paisa": 1}).Expect(http.StatusNotFound)
	if d := c.Get(path).Expect(http.StatusOK).Data(); d["is_archived"] != true {
		t.Fatal("admin can still read archived products")
	}
	if n := len(c.Get("/api/v1/admin/products?status=archived").Expect(http.StatusOK).List()); n != 1 {
		t.Fatalf("archived filter = %d", n)
	}
	if n := app.QueryInt(`SELECT count(*) FROM audit_logs WHERE action IN ('product.create','product.update','product.archive')`); n != 4 {
		t.Fatalf("product audit rows = %d", n)
	}
}

func TestPublicProductListing(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	grocery := createCategory(t, c, map[string]any{"name": "Grocery"})
	fashion := createCategory(t, c, map[string]any{"name": "Fashion"})

	mk := func(cat map[string]any, name string, regular int, sale any, stock int, featured bool) int64 {
		body := map[string]any{"category_id": id(cat), "name": name, "regular_price_paisa": regular, "stock_quantity": stock, "is_featured": featured}
		if sale != nil {
			body["sale_price_paisa"] = sale
		}
		return id(createProduct(t, c, body))
	}
	rice := mk(grocery, "Miniket Rice 5kg", 45000, 42000, 50, true)
	oil := mk(grocery, "Soybean Oil 1L", 19000, nil, 3, false)
	mk(grocery, "মসুর ডাল ১ কেজি", 14000, 12000, 0, false)
	mk(fashion, "Cotton Panjabi", 150000, nil, 10, true)
	inactive := mk(fashion, "Hidden Shirt", 1000, nil, 5, false)
	c.Put(fmt.Sprintf("/api/v1/admin/products/%d", inactive), map[string]any{"category_id": id(fashion), "name": "Hidden Shirt", "regular_price_paisa": 1000, "is_active": false}).Expect(http.StatusOK)

	pub := app.Client()
	all := pub.Get("/api/v1/products").Expect(http.StatusOK)
	list := all.List()
	if len(list) != 4 {
		t.Fatalf("visible products = %d", len(list))
	}
	// Card fields exactly as PLAN §7.
	want := map[string]bool{"id": true, "slug": true, "name": true, "primary_image_url": true, "regular_price_paisa": true,
		"sale_price_paisa": true, "discount_percent": true, "in_stock": true, "stock_quantity": true}
	for _, card := range list {
		for k := range card {
			if !want[k] {
				t.Fatalf("unexpected card field %q", k)
			}
		}
	}
	byName := map[string]map[string]any{}
	for _, card := range list {
		byName[card["name"].(string)] = card
	}
	if r := byName["Miniket Rice 5kg"]; r["discount_percent"].(float64) != 6 || r["in_stock"] != true {
		t.Fatalf("rice card: %v", r)
	}
	if _, has := byName["Miniket Rice 5kg"]["stock_quantity"]; has {
		t.Fatal("stock_quantity must be omitted above the low-stock threshold")
	}
	if byName["Soybean Oil 1L"]["stock_quantity"].(float64) != 3 {
		t.Fatal("low stock quantity must be shown")
	}
	if byName["মসুর ডাল ১ কেজি"]["in_stock"] != false {
		t.Fatal("out of stock")
	}

	names := func(q string) []string {
		var out []string
		for _, card := range pub.Get("/api/v1/products?" + q).Expect(http.StatusOK).List() {
			out = append(out, card["name"].(string))
		}
		return out
	}
	eq := func(got []string, want ...string) {
		t.Helper()
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	// Search (English, case-insensitive; Bangla; wildcard characters are literal).
	eq(names("q=RICE"), "Miniket Rice 5kg")
	eq(names("q="+url.QueryEscape("ডাল")), "মসুর ডাল ১ কেজি")
	eq(names("q=%25"))
	// Filters.
	eq(names("category=fashion"), "Cotton Panjabi")
	eq(names("category=does-not-exist"))
	eq(names("on_sale=true&sort=price_asc"), "মসুর ডাল ১ কেজি", "Miniket Rice 5kg")
	eq(names("featured=true&sort=price_desc"), "Cotton Panjabi", "Miniket Rice 5kg")
	// Sorts.
	eq(names("sort=price_asc"), "মসুর ডাল ১ কেজি", "Soybean Oil 1L", "Miniket Rice 5kg", "Cotton Panjabi")
	eq(names("sort=price_desc"), "Cotton Panjabi", "Miniket Rice 5kg", "Soybean Oil 1L", "মসুর ডাল ১ কেজি")
	eq(names("sort=newest"), "Cotton Panjabi", "মসুর ডাল ১ কেজি", "Soybean Oil 1L", "Miniket Rice 5kg")
	// Best selling: oil sold 5 in a verified order, rice 2; a pending order does not count.
	orderSQL := `WITH o AS (INSERT INTO orders (order_number, tracking_token_hash, status, payment_method, customer_name, customer_phone,
		shipping_address, district, subtotal_paisa, delivery_charge_paisa, total_paisa, payment_due_at)
		VALUES ($1, decode(md5($1), 'hex'), $2, 'BKASH', 'Test', '01712345678', 'Somewhere 123', 'Dhaka', 0, 0, 0, now()) RETURNING id)
		INSERT INTO order_items (order_id, product_id, product_name, product_slug, unit_price_paisa, regular_unit_price_paisa, quantity, line_total_paisa)
		SELECT o.id, $3, 'x', 'x', 0, 0, $4, 0 FROM o`
	app.Exec(orderSQL, "ORD-1", "DELIVERED", oil, 5)
	app.Exec(orderSQL, "ORD-2", "CONFIRMED", rice, 2)
	app.Exec(orderSQL, "ORD-3", "PENDING_PAYMENT", rice, 50)
	got := names("sort=best_selling")
	if got[0] != "Soybean Oil 1L" || got[1] != "Miniket Rice 5kg" {
		t.Fatalf("best_selling = %v", got)
	}
	// Pagination meta.
	page := pub.Get("/api/v1/products?page=2&page_size=3").Expect(http.StatusOK)
	meta := page.Map()["meta"].(map[string]any)
	if meta["page"].(float64) != 2 || meta["page_size"].(float64) != 3 || meta["total"].(float64) != 4 || meta["total_pages"].(float64) != 2 || len(page.List()) != 1 {
		t.Fatalf("meta: %v", meta)
	}
	// Invalid query values → 422.
	if f := pub.Get("/api/v1/products?sort=id%20DESC%20--&page=0&on_sale=maybe").Expect(http.StatusUnprocessableEntity).ErrorFields(); f["sort"] != "invalid_choice" || f["page"] == nil || f["on_sale"] == nil {
		t.Fatalf("fields: %v", f)
	}
}

func TestProductDetailAndRelated(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	cat := createCategory(t, c, map[string]any{"name": "Grocery"})
	other := createCategory(t, c, map[string]any{"name": "Fashion"})
	main := createProduct(t, c, map[string]any{"category_id": id(cat), "name": "Main", "regular_price_paisa": 1000, "stock_quantity": 9, "description": "Long text"})
	for i := 0; i < 10; i++ {
		createProduct(t, c, map[string]any{"category_id": id(cat), "name": fmt.Sprintf("Related %d", i), "regular_price_paisa": 1000, "stock_quantity": 9})
	}
	createProduct(t, c, map[string]any{"category_id": id(other), "name": "Unrelated", "regular_price_paisa": 1000})

	c.Post(fmt.Sprintf("/api/v1/admin/products/%d/images", id(main)),
		apptest.NewMultipart().File("images", "a.png", pngBytes(t)).File("images", "b.png", pngBytes(t)).Field("alt_text", "Main photo").Done()).
		Expect(http.StatusCreated)

	d := app.Client().Get("/api/v1/products/main").Expect(http.StatusOK).Data()
	if d["description"] != "Long text" || d["category"].(map[string]any)["slug"] != "grocery" {
		t.Fatalf("detail: %v", d)
	}
	images := d["images"].([]any)
	if len(images) != 2 || d["primary_image_url"] != images[0].(map[string]any)["url"] {
		t.Fatalf("images: %v", images)
	}
	related := d["related"].([]any)
	if len(related) != 8 {
		t.Fatalf("related = %d, want 8", len(related))
	}
	for _, r := range related {
		if n := r.(map[string]any)["name"].(string); n == "Main" || n == "Unrelated" {
			t.Fatalf("bad related product %s", n)
		}
	}
	app.Client().Get("/api/v1/products/NOT_A_SLUG").Expect(http.StatusNotFound)
}

func TestImageUploads(t *testing.T) {
	app := apptest.New(t)
	c := app.Admin()
	cat := createCategory(t, c, map[string]any{"name": "Grocery"})
	p := createProduct(t, c, map[string]any{"category_id": id(cat), "name": "Rice", "regular_price_paisa": 1000})
	path := fmt.Sprintf("/api/v1/admin/products/%d/images", id(p))

	// A text file named .png is rejected by content sniffing.
	if res := c.Post(path, apptest.NewMultipart().File("images", "photo.png", []byte("just some text, not an image")).Done()); res.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("fake png: %d %s", res.Code, res.Body)
	}
	// > 5 MB is rejected.
	big := append(pngBytes(t), bytes.Repeat([]byte{0}, 5<<20)...)
	if res := c.Post(path, apptest.NewMultipart().File("images", "big.png", big).Done()); res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("big: %d %s", res.Code, res.Body)
	}
	// JSON instead of multipart → 415.
	c.Post(path, map[string]any{}).Expect(http.StatusUnsupportedMediaType)

	imgs := c.Post(path, apptest.NewMultipart().File("images", "../../etc/x.png", pngBytes(t)).File("images", "b.png", pngBytes(t)).Done()).
		Expect(http.StatusCreated).List()
	if len(imgs) != 2 {
		t.Fatalf("images = %d", len(imgs))
	}
	url0 := imgs[0]["url"].(string)
	if !strings.HasPrefix(url0, "/uploads/products/") || strings.Contains(url0, "etc") || !strings.HasSuffix(url0, ".png") {
		t.Fatalf("url must be a random server-chosen key: %s", url0)
	}
	// The file is served from /uploads.
	served := app.Client().Get(url0).Expect(http.StatusOK)
	if served.Header.Get("Content-Type") != "image/png" || !strings.Contains(served.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("served headers: %v", served.Header)
	}
	app.Client().Get("/uploads/products/").Expect(http.StatusNotFound)
	app.Client().Get("/uploads/../go.mod").Expect(http.StatusNotFound)

	// Reorder: must contain exactly the product's images.
	id0, id1 := int64(imgs[0]["id"].(float64)), int64(imgs[1]["id"].(float64))
	c.Patch(path+"/order", map[string]any{"image_ids": []int64{id1}}).Expect(http.StatusUnprocessableEntity)
	c.Patch(path+"/order", map[string]any{"image_ids": []int64{id1, id1}}).Expect(http.StatusUnprocessableEntity)
	re := c.Patch(path+"/order", map[string]any{"image_ids": []int64{id1, id0}}).Expect(http.StatusOK).List()
	if int64(re[0]["id"].(float64)) != id1 {
		t.Fatal("reorder did not apply")
	}
	// Delete one image: file removed, remaining renumbered.
	left := c.Delete(fmt.Sprintf("%s/%d", path, id1)).Expect(http.StatusOK).List()
	if len(left) != 1 || left[0]["sort_order"].(float64) != 0 {
		t.Fatalf("after delete: %v", left)
	}
	app.Client().Get(re[0]["url"].(string)).Expect(http.StatusNotFound)
	c.Delete(fmt.Sprintf("%s/%d", path, id1)).Expect(http.StatusNotFound)

	// Category image.
	cimg := c.Post(fmt.Sprintf("/api/v1/admin/categories/%d/image", id(cat)), apptest.NewMultipart().File("image", "c.png", pngBytes(t)).Done()).
		Expect(http.StatusOK).Data()
	if !strings.HasPrefix(cimg["image_url"].(string), "/uploads/categories/") {
		t.Fatalf("category image: %v", cimg)
	}
}
