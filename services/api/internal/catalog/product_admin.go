package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// AdminCategoryRef is a small category reference for admin product rows.
type AdminCategoryRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AdminProduct is a row of the admin product list.
type AdminProduct struct {
	ID                int64            `json:"id"`
	Name              string           `json:"name"`
	Slug              string           `json:"slug"`
	SKU               *string          `json:"sku"`
	Category          AdminCategoryRef `json:"category"`
	RegularPricePaisa int64            `json:"regular_price_paisa"`
	SalePricePaisa    *int64           `json:"sale_price_paisa"`
	StockQuantity     int              `json:"stock_quantity"`
	LowStockThreshold int              `json:"low_stock_threshold"`
	IsLowStock        bool             `json:"is_low_stock"`
	IsActive          bool             `json:"is_active"`
	IsFeatured        bool             `json:"is_featured"`
	IsArchived        bool             `json:"is_archived"`
	PrimaryImageURL   *string          `json:"primary_image_url"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

// AdminImage is a gallery image with its id (admin view).
type AdminImage struct {
	ID        int64   `json:"id"`
	URL       string  `json:"url"`
	AltText   *string `json:"alt_text"`
	SortOrder int     `json:"sort_order"`
}

// AdminProductDetail is GET /admin/products/{id}.
type AdminProductDetail struct {
	AdminProduct
	ShortDescription *string      `json:"short_description"`
	Description      *string      `json:"description"`
	Images           []AdminImage `json:"images"`
}

// ProductRequest is the create/update body. stock_quantity is only allowed on
// create; afterwards stock changes go through stock adjustments (PLAN §6.7).
type ProductRequest struct {
	CategoryID        int64   `json:"category_id" validate:"required,min=1"`
	Name              string  `json:"name" validate:"notblank,max=200"`
	Slug              *string `json:"slug" validate:"omitempty,slug"`
	SKU               *string `json:"sku" validate:"omitempty,max=64"`
	ShortDescription  *string `json:"short_description" validate:"omitempty,max=500"`
	Description       *string `json:"description" validate:"omitempty,max=20000"`
	RegularPricePaisa int64   `json:"regular_price_paisa" validate:"min=1,max=100000000000"`
	SalePricePaisa    *int64  `json:"sale_price_paisa" validate:"omitempty,min=1,max=100000000000"`
	StockQuantity     *int    `json:"stock_quantity" validate:"omitempty,min=0,max=1000000"`
	LowStockThreshold *int    `json:"low_stock_threshold" validate:"omitempty,min=0,max=100000"`
	IsActive          *bool   `json:"is_active"`
	IsFeatured        *bool   `json:"is_featured"`
}

func (req *ProductRequest) normalize(create bool) map[string]string {
	req.Name = strings.TrimSpace(req.Name)
	req.SKU = trimPtr(req.SKU)
	req.ShortDescription = trimPtr(req.ShortDescription)
	req.Description = trimPtr(req.Description)
	req.Slug = trimPtr(req.Slug)
	fields := validate.Struct(req)
	if fields == nil {
		fields = map[string]string{}
	}
	if req.SalePricePaisa != nil && *req.SalePricePaisa >= req.RegularPricePaisa {
		if _, exists := fields["sale_price_paisa"]; !exists {
			fields["sale_price_paisa"] = "must_be_less_than_regular"
		}
	}
	if !create && req.StockQuantity != nil {
		fields["stock_quantity"] = "use_stock_adjustment"
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// Admin list sort whitelist.
var adminSorts = map[string]string{
	"newest":     "p.created_at DESC, p.id DESC",
	"oldest":     "p.created_at ASC, p.id ASC",
	"name_asc":   "p.name ASC, p.id ASC",
	"name_desc":  "p.name DESC, p.id DESC",
	"price_asc":  "COALESCE(p.sale_price_paisa, p.regular_price_paisa) ASC, p.id ASC",
	"price_desc": "COALESCE(p.sale_price_paisa, p.regular_price_paisa) DESC, p.id DESC",
	"stock_asc":  "p.stock_quantity ASC, p.id ASC",
	"stock_desc": "p.stock_quantity DESC, p.id DESC",
}

// AdminProductFilter is the parsed admin list query.
type AdminProductFilter struct {
	Q          string
	CategoryID *int64
	Status     string // active | inactive | archived | all ("" = not archived)
	LowStock   bool
	Featured   bool
	Sort       string
	Page       httpx.Page
}

// ParseAdminProductFilter reads the admin list query.
func ParseAdminProductFilter(r *http.Request) (AdminProductFilter, error) {
	q := r.URL.Query()
	fields := map[string]string{}
	f := AdminProductFilter{Q: strings.TrimSpace(q.Get("q")), Status: q.Get("status"), Sort: q.Get("sort")}
	if len(f.Q) > 200 {
		fields["q"] = "too_long"
	}
	switch f.Status {
	case "", "active", "inactive", "archived", "all":
	default:
		fields["status"] = "invalid_choice"
	}
	if f.Sort == "" {
		f.Sort = "newest"
	}
	if _, ok := adminSorts[f.Sort]; !ok {
		fields["sort"] = "invalid_choice"
	}
	f.CategoryID = httpx.QueryInt64(r, "category_id", fields)
	if b := httpx.QueryBool(r, "low_stock", fields); b != nil {
		f.LowStock = *b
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

const adminProductColumns = `p.id, p.name, p.slug, p.sku, c.id, c.name, p.regular_price_paisa, p.sale_price_paisa,
	p.stock_quantity, p.low_stock_threshold, p.is_active, p.is_featured, p.deleted_at IS NOT NULL,
	(SELECT i.storage_key FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order, i.id LIMIT 1),
	p.created_at, p.updated_at`

func (s *Service) scanAdminProduct(row pgx.Row, extra ...any) (AdminProduct, error) {
	var p AdminProduct
	var key *string
	dest := append([]any{&p.ID, &p.Name, &p.Slug, &p.SKU, &p.Category.ID, &p.Category.Name, &p.RegularPricePaisa, &p.SalePricePaisa,
		&p.StockQuantity, &p.LowStockThreshold, &p.IsActive, &p.IsFeatured, &p.IsArchived, &key, &p.CreatedAt, &p.UpdatedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return p, err
	}
	p.PrimaryImageURL = s.url(key)
	p.IsLowStock = p.StockQuantity <= p.LowStockThreshold
	return p, nil
}

// AdminListProducts lists products for the admin table.
func (s *Service) AdminListProducts(ctx context.Context, f AdminProductFilter) ([]AdminProduct, int64, error) {
	where := []string{}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	switch f.Status {
	case "":
		where = append(where, "p.deleted_at IS NULL")
	case "active":
		where = append(where, "p.deleted_at IS NULL AND p.is_active")
	case "inactive":
		where = append(where, "p.deleted_at IS NULL AND NOT p.is_active")
	case "archived":
		where = append(where, "p.deleted_at IS NOT NULL")
	}
	if f.Q != "" {
		ph := arg("%" + escapeLike(f.Q) + "%")
		where = append(where, "(p.name ILIKE "+ph+" OR p.sku ILIKE "+ph+" OR p.slug ILIKE "+ph+")")
	}
	if f.CategoryID != nil {
		ph := arg(*f.CategoryID)
		where = append(where, "(c.id = "+ph+" OR c.parent_id = "+ph+")")
	}
	if f.LowStock {
		where = append(where, "p.stock_quantity <= p.low_stock_threshold")
	}
	if f.Featured {
		where = append(where, "p.is_featured")
	}
	from := " FROM products p JOIN categories c ON c.id = p.category_id"
	if len(where) > 0 {
		from += " WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count admin products: %w", err)
	}
	order := adminSorts[f.Sort]
	if order == "" {
		order = adminSorts["newest"]
	}
	rows, err := s.pool.Query(ctx, "SELECT "+adminProductColumns+from+" ORDER BY "+order+
		" LIMIT "+arg(f.Page.Limit())+" OFFSET "+arg(f.Page.Offset()), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list admin products: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminProduct, error) { return s.scanAdminProduct(row) })
	return items, total, err
}

// AdminProduct returns one product (including archived ones) with images.
func (s *Service) AdminProduct(ctx context.Context, db database.DBTX, id int64) (*AdminProductDetail, error) {
	var d AdminProductDetail
	p, err := s.scanAdminProduct(db.QueryRow(ctx, "SELECT "+adminProductColumns+`, p.short_description, p.description
		FROM products p JOIN categories c ON c.id = p.category_id WHERE p.id = $1`, id), &d.ShortDescription, &d.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound()
	}
	if err != nil {
		return nil, err
	}
	d.AdminProduct = p
	d.Images, err = s.adminImages(ctx, db, id)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) adminImages(ctx context.Context, db database.DBTX, productID int64) ([]AdminImage, error) {
	rows, err := db.Query(ctx, `SELECT id, storage_key, alt_text, sort_order FROM product_images WHERE product_id = $1 ORDER BY sort_order, id`, productID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminImage, error) {
		var img AdminImage
		var key string
		err := row.Scan(&img.ID, &key, &img.AltText, &img.SortOrder)
		img.URL = s.store.PublicURL(key)
		return img, err
	})
}

func checkCategoryExists(ctx context.Context, tx pgx.Tx, id int64) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE id = $1 AND deleted_at IS NULL)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.Validation(map[string]string{"category_id": "not_found"})
	}
	return nil
}

func productConflict(err error) error {
	switch {
	case database.IsUniqueViolation(err, "products_slug_key"):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeSlugTaken, Message: "This slug is already used.",
			Fields: map[string]string{"slug": "taken"}}
	case database.IsUniqueViolation(err, "products_sku_key"):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeSKUTaken, Message: "This SKU is already used.",
			Fields: map[string]string{"sku": "taken"}}
	case database.IsCheckViolation(err, "products_sale_below_regular"):
		return httpx.Validation(map[string]string{"sale_price_paisa": "must_be_less_than_regular"})
	}
	return err
}

// CreateProduct creates a product; stock > 0 writes an INITIAL_STOCK movement in the same transaction.
func (s *Service) CreateProduct(ctx context.Context, req ProductRequest) (*AdminProductDetail, error) {
	if fields := req.normalize(true); fields != nil {
		return nil, httpx.Validation(fields)
	}
	stock, threshold, active, featured := 0, 5, true, false
	if req.StockQuantity != nil {
		stock = *req.StockQuantity
	}
	if req.LowStockThreshold != nil {
		threshold = *req.LowStockThreshold
	}
	if req.IsActive != nil {
		active = *req.IsActive
	}
	if req.IsFeatured != nil {
		featured = *req.IsFeatured
	}
	var out *AdminProductDetail
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := checkCategoryExists(ctx, tx, req.CategoryID); err != nil {
			return err
		}
		slug := ""
		if req.Slug != nil {
			slug = *req.Slug
		} else {
			var err error
			if slug, err = uniqueSlug(ctx, tx, "products", autoSlug(req.Name, "p"), 0); err != nil {
				return err
			}
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO products (category_id, name, slug, sku, short_description, description,
			regular_price_paisa, sale_price_paisa, stock_quantity, low_stock_threshold, is_active, is_featured)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			req.CategoryID, req.Name, slug, req.SKU, req.ShortDescription, req.Description, req.RegularPricePaisa,
			req.SalePricePaisa, stock, threshold, active, featured).Scan(&id)
		if err != nil {
			return productConflict(err)
		}
		if err := inventory.RecordInitialStock(ctx, tx, id, stock, httpx.AdminID(ctx)); err != nil {
			return err
		}
		if err := audit.Write(ctx, tx, audit.ActionProductCreate, audit.EntityProduct, id, map[string]any{
			"name": req.Name, "slug": slug, "regular_price_paisa": req.RegularPricePaisa, "sale_price_paisa": req.SalePricePaisa, "stock_quantity": stock,
		}); err != nil {
			return err
		}
		out, err = s.AdminProduct(ctx, tx, id)
		return err
	})
	return out, err
}

// UpdateProduct replaces a live product's fields. Stock is never changed here.
// A nil slug keeps the current slug; nil flags/threshold keep current values.
func (s *Service) UpdateProduct(ctx context.Context, id int64, req ProductRequest) (*AdminProductDetail, error) {
	if fields := req.normalize(false); fields != nil {
		return nil, httpx.Validation(fields)
	}
	var out *AdminProductDetail
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var curSlug string
		var curThreshold int
		var curActive, curFeatured bool
		err := tx.QueryRow(ctx, `SELECT slug, low_stock_threshold, is_active, is_featured FROM products
			WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&curSlug, &curThreshold, &curActive, &curFeatured)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if err := checkCategoryExists(ctx, tx, req.CategoryID); err != nil {
			return err
		}
		slug := curSlug
		if req.Slug != nil {
			slug = *req.Slug
		}
		if req.LowStockThreshold != nil {
			curThreshold = *req.LowStockThreshold
		}
		if req.IsActive != nil {
			curActive = *req.IsActive
		}
		if req.IsFeatured != nil {
			curFeatured = *req.IsFeatured
		}
		_, err = tx.Exec(ctx, `UPDATE products SET category_id = $2, name = $3, slug = $4, sku = $5, short_description = $6,
			description = $7, regular_price_paisa = $8, sale_price_paisa = $9, low_stock_threshold = $10, is_active = $11, is_featured = $12
			WHERE id = $1`, id, req.CategoryID, req.Name, slug, req.SKU, req.ShortDescription, req.Description,
			req.RegularPricePaisa, req.SalePricePaisa, curThreshold, curActive, curFeatured)
		if err != nil {
			return productConflict(err)
		}
		if err := audit.Write(ctx, tx, audit.ActionProductUpdate, audit.EntityProduct, id, map[string]any{
			"name": req.Name, "slug": slug, "regular_price_paisa": req.RegularPricePaisa, "sale_price_paisa": req.SalePricePaisa,
			"is_active": curActive, "is_featured": curFeatured,
		}); err != nil {
			return err
		}
		out, err = s.AdminProduct(ctx, tx, id)
		return err
	})
	return out, err
}

// ArchiveProduct soft-deletes a product. Order history keeps its snapshots.
func (s *Service) ArchiveProduct(ctx context.Context, id int64) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `UPDATE products SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.ActionProductArchive, audit.EntityProduct, id, map[string]any{"name": name})
	})
}

// ---- handlers ----------------------------------------------------------

// AdminListProducts handles GET /admin/products.
func (h *Handler) AdminListProducts(w http.ResponseWriter, r *http.Request) {
	f, err := ParseAdminProductFilter(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items, total, err := h.svc.AdminListProducts(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Paged(w, items, httpx.NewMeta(f.Page, total))
}

// AdminGetProduct handles GET /admin/products/{id}.
func (h *Handler) AdminGetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := h.svc.AdminProduct(r.Context(), h.svc.pool, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, p)
}

// AdminCreateProduct handles POST /admin/products.
func (h *Handler) AdminCreateProduct(w http.ResponseWriter, r *http.Request) {
	var req ProductRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := h.svc.CreateProduct(r.Context(), req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Created(w, p)
}

// AdminUpdateProduct handles PUT /admin/products/{id}.
func (h *Handler) AdminUpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req ProductRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := h.svc.UpdateProduct(r.Context(), id, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, p)
}

// AdminArchiveProduct handles DELETE /admin/products/{id}.
func (h *Handler) AdminArchiveProduct(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.ArchiveProduct(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}
