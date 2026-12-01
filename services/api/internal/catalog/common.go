// Package catalog implements categories and products (public storefront and admin).
package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// Error codes.
const (
	CodeSlugTaken           = "SLUG_TAKEN"
	CodeSKUTaken            = "SKU_TAKEN"
	CodeCategoryHasProducts = "CATEGORY_HAS_PRODUCTS"
	CodeCategoryHasChildren = "CATEGORY_HAS_CHILDREN"
	CodeTooManyImages       = "TOO_MANY_IMAGES"
)

// MaxImagesPerProduct limits the gallery size.
const MaxImagesPerProduct = 10

// SalesStatuses are the order statuses that count as sales (PLAN §2).
var SalesStatuses = []string{"PAYMENT_VERIFIED", "CONFIRMED", "PROCESSING", "SHIPPED", "DELIVERED"}

// Service implements categories and products.
type Service struct {
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewService creates the catalog service.
func NewService(pool *pgxpool.Pool, store storage.Storage) *Service {
	return &Service{pool: pool, store: store}
}

func (s *Service) url(key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u := s.store.PublicURL(*key)
	return &u
}

// uniqueSlug returns base, or base-2, base-3, ... — the first slug not used by a
// live row of table (excluding excludeID).
func uniqueSlug(ctx context.Context, db database.DBTX, table, base string, excludeID int64) (string, error) {
	if table != "categories" && table != "products" {
		return "", fmt.Errorf("uniqueSlug: unsupported table %q", table)
	}
	rows, err := db.Query(ctx, `SELECT slug FROM `+table+`
		WHERE deleted_at IS NULL AND id <> $3 AND (slug = $1 OR slug LIKE $2)`,
		base, escapeLike(base)+"-%", excludeID)
	if err != nil {
		return "", fmt.Errorf("check slugs: %w", err)
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var sl string
		if err := rows.Scan(&sl); err != nil {
			return "", err
		}
		used[sl] = true
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if !used[base] {
		return base, nil
	}
	for i := 2; i < 10000; i++ {
		c := fmt.Sprintf("%s-%d", base, i)
		if !used[c] {
			return c, nil
		}
	}
	return "", fmt.Errorf("uniqueSlug: no free slug for %q", base)
}

// autoSlug builds a slug from an English name, or prefix-<random6> for non-Latin names (PLAN §2).
func autoSlug(name, prefix string) string {
	if s := validate.Slugify(name); s != "" {
		return s
	}
	return validate.RandomSlug(prefix)
}

// escapeLike escapes LIKE/ILIKE wildcards so user input is matched literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil
	}
	return &t
}

// DiscountPercent is the floored whole-number discount (same rule as apps/web/lib/money.ts).
func DiscountPercent(regular int64, sale *int64) int {
	if sale == nil || regular <= 0 || *sale <= 0 || *sale >= regular {
		return 0
	}
	return int((regular - *sale) * 100 / regular)
}

// EffectivePrice is what a customer pays per unit.
func EffectivePrice(regular int64, sale *int64) int64 {
	if sale != nil && *sale > 0 && *sale < regular {
		return *sale
	}
	return regular
}

func validateStruct(v any) map[string]string { return validate.Struct(v) }
