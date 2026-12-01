package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// PublicCategory is the storefront view (no internal ids).
type PublicCategory struct {
	Name        string           `json:"name"`
	Slug        string           `json:"slug"`
	Description *string          `json:"description"`
	ImageURL    *string          `json:"image_url"`
	Children    []PublicCategory `json:"children"`
}

// PublicCategoryRef is a small parent reference.
type PublicCategoryRef struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// PublicCategoryDetail is GET /categories/{slug}.
type PublicCategoryDetail struct {
	PublicCategory
	Parent *PublicCategoryRef `json:"parent"`
}

// AdminCategory is the admin view.
type AdminCategory struct {
	ID            int64     `json:"id"`
	ParentID      *int64    `json:"parent_id"`
	Name          string    `json:"name"`
	Slug          string    `json:"slug"`
	Description   *string   `json:"description"`
	ImageURL      *string   `json:"image_url"`
	SortOrder     int       `json:"sort_order"`
	IsActive      bool      `json:"is_active"`
	ProductCount  int       `json:"product_count"`
	ChildrenCount int       `json:"children_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CategoryRequest is the create/update body.
type CategoryRequest struct {
	Name        string  `json:"name" validate:"notblank,max=120"`
	Slug        *string `json:"slug" validate:"omitempty,slug"`
	ParentID    *int64  `json:"parent_id" validate:"omitempty,min=1"`
	Description *string `json:"description" validate:"omitempty,max=2000"`
	SortOrder   int     `json:"sort_order" validate:"min=-100000,max=100000"`
	IsActive    *bool   `json:"is_active"`
}

// visibleCategorySQL restricts c to categories visible in the storefront.
const visibleCategorySQL = `c.deleted_at IS NULL AND c.is_active
	AND (c.parent_id IS NULL OR EXISTS (SELECT 1 FROM categories pc WHERE pc.id = c.parent_id AND pc.deleted_at IS NULL AND pc.is_active))`

type catRow struct {
	id       int64
	parentID *int64
	PublicCategory
}

// PublicTree returns active top-level categories with their active children.
func (s *Service) PublicTree(ctx context.Context) ([]PublicCategory, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.parent_id, c.name, c.slug, c.description, c.image_key
		FROM categories c WHERE `+visibleCategorySQL+` ORDER BY c.sort_order, c.name, c.id`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (catRow, error) {
		var c catRow
		var key *string
		err := row.Scan(&c.id, &c.parentID, &c.Name, &c.Slug, &c.Description, &key)
		c.ImageURL = s.url(key)
		c.Children = []PublicCategory{}
		return c, err
	})
	if err != nil {
		return nil, err
	}
	children := map[int64][]PublicCategory{}
	for _, c := range all {
		if c.parentID != nil {
			children[*c.parentID] = append(children[*c.parentID], c.PublicCategory)
		}
	}
	out := []PublicCategory{}
	for _, c := range all {
		if c.parentID == nil {
			pc := c.PublicCategory
			if ch := children[c.id]; ch != nil {
				pc.Children = ch
			}
			out = append(out, pc)
		}
	}
	return out, nil
}

// visibleCategoryBySlug returns the id and detail of a visible category.
func (s *Service) visibleCategoryBySlug(ctx context.Context, slug string) (int64, *PublicCategoryDetail, error) {
	if !validate.IsSlug(slug) {
		return 0, nil, httpx.NotFound()
	}
	var id int64
	var parentID *int64
	var key *string
	d := &PublicCategoryDetail{}
	err := s.pool.QueryRow(ctx, `SELECT c.id, c.parent_id, c.name, c.slug, c.description, c.image_key
		FROM categories c WHERE c.slug = $1 AND `+visibleCategorySQL, slug).
		Scan(&id, &parentID, &d.Name, &d.Slug, &d.Description, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, httpx.NotFound()
	}
	if err != nil {
		return 0, nil, fmt.Errorf("get category: %w", err)
	}
	d.ImageURL = s.url(key)
	d.Children = []PublicCategory{}
	if parentID != nil {
		d.Parent = &PublicCategoryRef{}
		if err := s.pool.QueryRow(ctx, `SELECT name, slug FROM categories WHERE id = $1`, *parentID).Scan(&d.Parent.Name, &d.Parent.Slug); err != nil {
			return 0, nil, fmt.Errorf("get parent category: %w", err)
		}
	}
	return id, d, nil
}

// PublicCategory returns a visible category with its visible children.
func (s *Service) PublicCategory(ctx context.Context, slug string) (*PublicCategoryDetail, error) {
	id, d, err := s.visibleCategoryBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT c.name, c.slug, c.description, c.image_key FROM categories c
		WHERE c.parent_id = $1 AND c.deleted_at IS NULL AND c.is_active ORDER BY c.sort_order, c.name, c.id`, id)
	if err != nil {
		return nil, err
	}
	d.Children, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (PublicCategory, error) {
		var c PublicCategory
		var key *string
		err := row.Scan(&c.Name, &c.Slug, &c.Description, &key)
		c.ImageURL = s.url(key)
		c.Children = []PublicCategory{}
		return c, err
	})
	return d, err
}

const adminCategorySelect = `SELECT c.id, c.parent_id, c.name, c.slug, c.description, c.image_key, c.sort_order, c.is_active,
	(SELECT count(*) FROM products p WHERE p.category_id = c.id AND p.deleted_at IS NULL),
	(SELECT count(*) FROM categories ch WHERE ch.parent_id = c.id AND ch.deleted_at IS NULL),
	c.created_at, c.updated_at FROM categories c`

func (s *Service) scanAdminCategory(row pgx.Row) (AdminCategory, error) {
	var c AdminCategory
	var key *string
	err := row.Scan(&c.ID, &c.ParentID, &c.Name, &c.Slug, &c.Description, &key, &c.SortOrder, &c.IsActive,
		&c.ProductCount, &c.ChildrenCount, &c.CreatedAt, &c.UpdatedAt)
	c.ImageURL = s.url(key)
	return c, err
}

// AdminCategories lists all live categories (flat; parents first, then by sort order).
func (s *Service) AdminCategories(ctx context.Context) ([]AdminCategory, error) {
	rows, err := s.pool.Query(ctx, adminCategorySelect+` WHERE c.deleted_at IS NULL
		ORDER BY COALESCE(c.parent_id, c.id), c.parent_id NULLS FIRST, c.sort_order, c.name, c.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminCategory, error) { return s.scanAdminCategory(row) })
}

func (s *Service) adminCategory(ctx context.Context, db database.DBTX, id int64) (*AdminCategory, error) {
	c, err := s.scanAdminCategory(db.QueryRow(ctx, adminCategorySelect+` WHERE c.id = $1 AND c.deleted_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (req *CategoryRequest) normalize() map[string]string {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = trimPtr(req.Description)
	if req.Slug != nil {
		s := strings.TrimSpace(*req.Slug)
		req.Slug = &s
		if s == "" {
			req.Slug = nil
		}
	}
	return validate.Struct(req)
}

// checkParent enforces max depth 2: the parent must be a live top-level category.
func checkParent(ctx context.Context, tx pgx.Tx, parentID *int64, selfID int64) error {
	if parentID == nil {
		return nil
	}
	if *parentID == selfID {
		return httpx.Validation(map[string]string{"parent_id": "invalid_parent"})
	}
	var grand *int64
	err := tx.QueryRow(ctx, `SELECT parent_id FROM categories WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, *parentID).Scan(&grand)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Validation(map[string]string{"parent_id": "not_found"})
	}
	if err != nil {
		return err
	}
	if grand != nil {
		return httpx.Validation(map[string]string{"parent_id": "max_depth"})
	}
	return nil
}

func slugConflict(err error, index string) error {
	if database.IsUniqueViolation(err, index) {
		return &httpx.Error{Status: http.StatusConflict, Code: CodeSlugTaken, Message: "This slug is already used.",
			Fields: map[string]string{"slug": "taken"}}
	}
	return err
}

// CreateCategory creates a category.
func (s *Service) CreateCategory(ctx context.Context, req CategoryRequest) (*AdminCategory, error) {
	if fields := req.normalize(); fields != nil {
		return nil, httpx.Validation(fields)
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	var out *AdminCategory
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := checkParent(ctx, tx, req.ParentID, 0); err != nil {
			return err
		}
		slug := ""
		if req.Slug != nil {
			slug = *req.Slug
		} else {
			var err error
			if slug, err = uniqueSlug(ctx, tx, "categories", autoSlug(req.Name, "c"), 0); err != nil {
				return err
			}
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO categories (parent_id, name, slug, description, sort_order, is_active)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, req.ParentID, req.Name, slug, req.Description, req.SortOrder, active).Scan(&id)
		if err != nil {
			return slugConflict(err, "categories_slug_key")
		}
		if err := audit.Write(ctx, tx, audit.ActionCategoryCreate, audit.EntityCategory, id, map[string]any{"name": req.Name, "slug": slug}); err != nil {
			return err
		}
		out, err = s.adminCategory(ctx, tx, id)
		return err
	})
	return out, err
}

// UpdateCategory replaces a category's fields. A nil slug keeps the current slug
// (renaming does not break existing links); a nil is_active keeps the current value.
func (s *Service) UpdateCategory(ctx context.Context, id int64, req CategoryRequest) (*AdminCategory, error) {
	if fields := req.normalize(); fields != nil {
		return nil, httpx.Validation(fields)
	}
	var out *AdminCategory
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var curSlug string
		var curActive bool
		err := tx.QueryRow(ctx, `SELECT slug, is_active FROM categories WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&curSlug, &curActive)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if err := checkParent(ctx, tx, req.ParentID, id); err != nil {
			return err
		}
		if req.ParentID != nil {
			var hasChildren bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE parent_id = $1 AND deleted_at IS NULL)`, id).Scan(&hasChildren); err != nil {
				return err
			}
			if hasChildren {
				return httpx.Validation(map[string]string{"parent_id": "max_depth"})
			}
		}
		slug := curSlug
		if req.Slug != nil {
			slug = *req.Slug
		}
		active := curActive
		if req.IsActive != nil {
			active = *req.IsActive
		}
		_, err = tx.Exec(ctx, `UPDATE categories SET parent_id = $2, name = $3, slug = $4, description = $5, sort_order = $6, is_active = $7
			WHERE id = $1`, id, req.ParentID, req.Name, slug, req.Description, req.SortOrder, active)
		if err != nil {
			return slugConflict(err, "categories_slug_key")
		}
		if err := audit.Write(ctx, tx, audit.ActionCategoryUpdate, audit.EntityCategory, id, map[string]any{"name": req.Name, "slug": slug, "is_active": active}); err != nil {
			return err
		}
		out, err = s.adminCategory(ctx, tx, id)
		return err
	})
	return out, err
}

// DeleteCategory soft-deletes a category without live products or children (else 409).
func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `SELECT name FROM categories WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		var products, children int
		if err := tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM products WHERE category_id = $1 AND deleted_at IS NULL),
			(SELECT count(*) FROM categories WHERE parent_id = $1 AND deleted_at IS NULL)`, id).Scan(&products, &children); err != nil {
			return err
		}
		if children > 0 {
			return httpx.Conflict(CodeCategoryHasChildren, fmt.Sprintf("This category has %d sub-categories. Move or delete them first.", children))
		}
		if products > 0 {
			return httpx.Conflict(CodeCategoryHasProducts, fmt.Sprintf("This category has %d products. Move or archive them first.", products))
		}
		if _, err := tx.Exec(ctx, `UPDATE categories SET deleted_at = now(), is_active = false WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.ActionCategoryDelete, audit.EntityCategory, id, map[string]any{"name": name})
	})
}

// SetCategoryImage stores a new category image (the old file is removed after commit).
func (s *Service) SetCategoryImage(ctx context.Context, id int64, img *storage.ValidatedImage) (*AdminCategory, error) {
	key := storage.NewKey("categories", img.Ext, time.Now())
	if err := s.store.Put(ctx, storage.Public, key, bytes.NewReader(img.Data)); err != nil {
		return nil, httpx.Internal(err)
	}
	var old *string
	var out *AdminCategory
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT image_key FROM categories WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&old)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE categories SET image_key = $2 WHERE id = $1`, id, key); err != nil {
			return err
		}
		if err := audit.Write(ctx, tx, audit.ActionCategoryImage, audit.EntityCategory, id, map[string]any{"key": key}); err != nil {
			return err
		}
		out, err = s.adminCategory(ctx, tx, id)
		return err
	})
	if err != nil {
		_ = s.store.Delete(context.WithoutCancel(ctx), storage.Public, key)
		return nil, err
	}
	if old != nil {
		if err := s.store.Delete(ctx, storage.Public, *old); err != nil {
			slog.WarnContext(ctx, "delete old category image", "error", err.Error())
		}
	}
	return out, nil
}

// ---- handlers ----------------------------------------------------------

// Handler exposes the catalog endpoints.
type Handler struct{ svc *Service }

// NewHandler creates the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func publicCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "public, max-age=30")
}

// PublicCategories handles GET /categories.
func (h *Handler) PublicCategories(w http.ResponseWriter, r *http.Request) {
	tree, err := h.svc.PublicTree(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	publicCache(w)
	httpx.OK(w, tree)
}

// PublicCategory handles GET /categories/{slug}.
func (h *Handler) PublicCategory(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.PublicCategory(r.Context(), pathSlug(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	publicCache(w)
	httpx.OK(w, c)
}

// AdminListCategories handles GET /admin/categories.
func (h *Handler) AdminListCategories(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.AdminCategories(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, list)
}

// AdminCreateCategory handles POST /admin/categories.
func (h *Handler) AdminCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req CategoryRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.svc.CreateCategory(r.Context(), req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Created(w, c)
}

// AdminUpdateCategory handles PUT /admin/categories/{id}.
func (h *Handler) AdminUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req CategoryRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.svc.UpdateCategory(r.Context(), id, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, c)
}

// AdminDeleteCategory handles DELETE /admin/categories/{id}.
func (h *Handler) AdminDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

// AdminCategoryImage handles POST /admin/categories/{id}/image.
func (h *Handler) AdminCategoryImage(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	img, err := storage.SingleImage(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := h.svc.SetCategoryImage(r.Context(), id, img)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, c)
}
