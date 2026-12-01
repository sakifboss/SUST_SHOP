// Package order implements checkout quotes, order creation, tracking and the
// order status machine.
package order

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/catalog"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
)

// Item problems shown to the customer (quote) or returned as errors (order).
const (
	ProblemUnavailable       = "UNAVAILABLE"
	ProblemOutOfStock        = "OUT_OF_STOCK"
	ProblemInsufficientStock = "INSUFFICIENT_STOCK"
)

// Limits (PLAN §6.1).
const (
	MaxItems    = 50
	MaxQuantity = 100
)

// ItemRequest is one requested cart line. Only the id and quantity are accepted
// from the client; prices always come from the database (golden rule 1).
type ItemRequest struct {
	ProductID int64 `json:"product_id" validate:"min=1"`
	Quantity  int   `json:"quantity" validate:"min=1,max=100"`
}

// productRow is the current state of a product as needed for pricing.
type productRow struct {
	ID           int64
	Name         string
	Slug         string
	ImageKey     *string
	RegularPaisa int64
	SalePaisa    *int64
	Stock        int
	Sellable     bool // active, not archived, category (and parent) active and live
}

func (p productRow) unitPrice() int64 { return catalog.EffectivePrice(p.RegularPaisa, p.SalePaisa) }

// loadProducts reads the products for ids. With lock=true rows are locked
// FOR UPDATE in ascending id order (order creation); otherwise it is a plain read (quote).
func loadProducts(ctx context.Context, db database.DBTX, ids []int64, lock bool) (map[int64]productRow, error) {
	sql := `SELECT p.id, p.name, p.slug,
			(SELECT i.storage_key FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order, i.id LIMIT 1),
			p.regular_price_paisa, p.sale_price_paisa, p.stock_quantity,
			(p.is_active AND c.deleted_at IS NULL AND c.is_active AND (c.parent_id IS NULL OR EXISTS (
				SELECT 1 FROM categories pc WHERE pc.id = c.parent_id AND pc.deleted_at IS NULL AND pc.is_active)))
		FROM products p JOIN categories c ON c.id = p.category_id
		WHERE p.id = ANY($1) AND p.deleted_at IS NULL
		ORDER BY p.id`
	if lock {
		sql += ` FOR UPDATE OF p`
	}
	rows, err := db.Query(ctx, sql, ids)
	if err != nil {
		return nil, fmt.Errorf("load products: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (productRow, error) {
		var p productRow
		err := row.Scan(&p.ID, &p.Name, &p.Slug, &p.ImageKey, &p.RegularPaisa, &p.SalePaisa, &p.Stock, &p.Sellable)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan products: %w", err)
	}
	out := make(map[int64]productRow, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out, nil
}

// mergeItems sums duplicate product ids (sorted by id). Quantities are capped
// later by validation of the merged result.
func mergeItems(items []ItemRequest) []inventory.Line {
	lines := make([]inventory.Line, len(items))
	for i, it := range items {
		lines[i] = inventory.Line{ProductID: it.ProductID, Quantity: it.Quantity}
	}
	return inventory.MergeLines(lines)
}

func ids(lines []inventory.Line) []int64 {
	out := make([]int64, len(lines))
	for i, l := range lines {
		out[i] = l.ProductID
	}
	return out
}
