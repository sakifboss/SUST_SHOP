package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// ProductCard is the public product summary (PLAN §7, field list is fixed).
type ProductCard struct {
	ID                int64   `json:"id"`
	Slug              string  `json:"slug"`
	Name              string  `json:"name"`
	PrimaryImageURL   *string `json:"primary_image_url"`
	RegularPricePaisa int64   `json:"regular_price_paisa"`
	SalePricePaisa    *int64  `json:"sale_price_paisa"`
	DiscountPercent   int     `json:"discount_percent"`
	InStock           bool    `json:"in_stock"`
	// Only present when stock is at or below the low-stock threshold ("only 3 left").
	StockQuantity *int `json:"stock_quantity,omitempty"`
}

// PublicImage is a gallery image.
type PublicImage struct {
	URL     string  `json:"url"`
	AltText *string `json:"alt_text"`
}

// ProductDetail is GET /products/{slug}.
type ProductDetail struct {
	ProductCard
	SKU              *string           `json:"sku"`
	ShortDescription *string           `json:"short_description"`
	Description      *string           `json:"description"`
	Category         PublicCategoryRef `json:"category"`
	Images           []PublicImage     `json:"images"`
	Related          []ProductCard     `json:"related"`
}

// ProductFilter is the parsed GET /products query.
type ProductFilter struct {
	Q        string
	Category string
	Sort     string
	OnSale   bool
	Featured bool
	Page     httpx.Page
}

// Public sort whitelist: user input never reaches SQL directly (golden rule 6).
var publicSorts = map[string]string{
	"newest":       "p.created_at DESC, p.id DESC",
	"price_asc":    "COALESCE(p.sale_price_paisa, p.regular_price_paisa) ASC, p.id DESC",
	"price_desc":   "COALESCE(p.sale_price_paisa, p.regular_price_paisa) DESC, p.id DESC",
	"best_selling": "COALESCE(bs.sold, 0) DESC, p.created_at DESC, p.id DESC",
}

// visibleProductFrom joins products to their category and keeps only products
// shown in the storefront: not archived, active, in an active live category
// whose parent (if any) is also active and live.
const visibleProductFrom = `FROM products p
	JOIN categories c ON c.id = p.category_id
	WHERE p.deleted_at IS NULL AND p.is_active AND ` + visibleCategorySQL

const cardColumns = `p.id, p.slug, p.name,
	(SELECT i.storage_key FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order, i.id LIMIT 1),
	p.regular_price_paisa, p.sale_price_paisa, p.stock_quantity, p.low_stock_threshold`

func (s *Service) scanCard(row pgx.Row) (ProductCard, error) {
	var c ProductCard
	var key *string
	var stock, threshold int
	if err := row.Scan(&c.ID, &c.Slug, &c.Name, &key, &c.RegularPricePaisa, &c.SalePricePaisa, &stock, &threshold); err != nil {
		return c, err
	}
	c.PrimaryImageURL = s.url(key)
	c.DiscountPercent = DiscountPercent(c.RegularPricePaisa, c.SalePricePaisa)
	c.InStock = stock > 0
	if stock <= threshold {
		c.StockQuantity = &stock
	}
	return c, nil
}

// ParseProductFilter reads and validates the public listing query.
func ParseProductFilter(r *http.Request) (ProductFilter, error) {
	q := r.URL.Query()
	fields := map[string]string{}
	f := ProductFilter{
		Q:        strings.TrimSpace(q.Get("q")),
		Category: strings.TrimSpace(q.Get("category")),
		Sort:     q.Get("sort"),
	}
	if utf8.RuneCountInString(f.Q) > 100 {
		fields["q"] = "too_long"
	}
	if f.Sort == "" {
		f.Sort = "newest"
	}
	if _, ok := publicSorts[f.Sort]; !ok {
		fields["sort"] = "invalid_choice"
	}
	if b := httpx.QueryBool(r, "on_sale", fields); b != nil {
		f.OnSale = *b
	}
	if b := httpx.QueryBool(r, "featured", fields); b != nil {
		f.Featured = *b
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		fields = validate.Merge(fields, httpx.AsError(err).Fields)
	}
	f.Page = page
	if len(fields) > 0 {
		return f, httpx.Validation(fields)
	}
	return f, nil
}

// ListProducts returns a page of visible products.
func (s *Service) ListProducts(ctx context.Context, f ProductFilter) ([]ProductCard, int64, error) {
	where := []string{}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Q != "" {
		// ILIKE '%q%' uses the pg_trgm GIN index and works for Bangla and English.
		where = append(where, "p.name ILIKE "+arg("%"+escapeLike(f.Q)+"%"))
	}
	if f.Category != "" {
		id, _, err := s.visibleCategoryBySlug(ctx, f.Category)
		var he *httpx.Error
		if errors.As(err, &he) && he.Status == http.StatusNotFound {
			return []ProductCard{}, 0, nil
		}
		if err != nil {
			return nil, 0, err
		}
		ph := arg(id)
		where = append(where, "(c.id = "+ph+" OR c.parent_id = "+ph+")")
	}
	if f.OnSale {
		where = append(where, "p.sale_price_paisa IS NOT NULL")
	}
	if f.Featured {
		where = append(where, "p.is_featured")
	}
	filter := ""
	if len(where) > 0 {
		filter = " AND " + strings.Join(where, " AND ")
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) "+visibleProductFrom+filter, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}
	if total == 0 {
		return []ProductCard{}, 0, nil
	}

	order := publicSorts[f.Sort] // validated by ParseProductFilter
	if order == "" {
		order = publicSorts["newest"]
	}
	from := visibleProductFrom
	if f.Sort == "best_selling" {
		from = `FROM products p
			JOIN categories c ON c.id = p.category_id
			LEFT JOIN (SELECT oi.product_id, SUM(oi.quantity) AS sold
				FROM order_items oi JOIN orders o ON o.id = oi.order_id
				WHERE o.status = ANY(` + arg(SalesStatuses) + `) GROUP BY oi.product_id) bs ON bs.product_id = p.id
			WHERE p.deleted_at IS NULL AND p.is_active AND ` + visibleCategorySQL
	}
	sql := "SELECT " + cardColumns + " " + from + filter + " ORDER BY " + order +
		" LIMIT " + arg(f.Page.Limit()) + " OFFSET " + arg(f.Page.Offset())
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	cards, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProductCard, error) { return s.scanCard(row) })
	return cards, total, err
}

// ProductBySlug returns a visible product with images and related products.
func (s *Service) ProductBySlug(ctx context.Context, slug string) (*ProductDetail, error) {
	if !validate.IsSlug(slug) {
		return nil, httpx.NotFound()
	}
	var d ProductDetail
	var key *string
	var stock, threshold int
	var categoryID int64
	err := s.pool.QueryRow(ctx, `SELECT `+cardColumns+`, p.sku, p.short_description, p.description, c.id, c.name, c.slug
		`+visibleProductFrom+` AND p.slug = $1`, slug).
		Scan(&d.ID, &d.Slug, &d.Name, &key, &d.RegularPricePaisa, &d.SalePricePaisa, &stock, &threshold,
			&d.SKU, &d.ShortDescription, &d.Description, &categoryID, &d.Category.Name, &d.Category.Slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("get product: %w", err)
	}
	d.PrimaryImageURL = s.url(key)
	d.DiscountPercent = DiscountPercent(d.RegularPricePaisa, d.SalePricePaisa)
	d.InStock = stock > 0
	if stock <= threshold {
		d.StockQuantity = &stock
	}

	rows, err := s.pool.Query(ctx, `SELECT storage_key, alt_text FROM product_images WHERE product_id = $1 ORDER BY sort_order, id`, d.ID)
	if err != nil {
		return nil, err
	}
	d.Images, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (PublicImage, error) {
		var img PublicImage
		var k string
		err := row.Scan(&k, &img.AltText)
		img.URL = s.store.PublicURL(k)
		return img, err
	})
	if err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx, `SELECT `+cardColumns+` `+visibleProductFrom+`
		AND p.category_id = $1 AND p.id <> $2
		ORDER BY (p.stock_quantity > 0) DESC, p.is_featured DESC, p.created_at DESC, p.id DESC LIMIT 8`, categoryID, d.ID)
	if err != nil {
		return nil, err
	}
	d.Related, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProductCard, error) { return s.scanCard(row) })
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func pathSlug(r *http.Request) string { return chi.URLParam(r, "slug") }

// PublicProducts handles GET /products.
func (h *Handler) PublicProducts(w http.ResponseWriter, r *http.Request) {
	f, err := ParseProductFilter(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	cards, total, err := h.svc.ListProducts(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	publicCache(w)
	httpx.Paged(w, cards, httpx.NewMeta(f.Page, total))
}

// PublicProduct handles GET /products/{slug}.
func (h *Handler) PublicProduct(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.ProductBySlug(r.Context(), pathSlug(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	publicCache(w)
	httpx.OK(w, d)
}
