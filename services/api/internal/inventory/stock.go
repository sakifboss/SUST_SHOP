// Package inventory owns stock changes: order reservations and releases,
// manual adjustments, the movement ledger and the low-stock list.
package inventory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
)

// Movement types (match the CHECK constraint).
const (
	MovementInitial  = "INITIAL_STOCK"
	MovementManual   = "MANUAL_ADJUSTMENT"
	MovementReserved = "ORDER_RESERVED"
	MovementReleased = "ORDER_RELEASED"
)

// CodeInsufficientStock is the 409 code for stock shortages (PLAN §6.1).
const CodeInsufficientStock = "INSUFFICIENT_STOCK"

// Line is a product quantity in an order.
type Line struct {
	ProductID int64
	Quantity  int
}

// Shortage describes one product without enough stock.
type Shortage struct {
	ProductID int64 `json:"product_id"`
	Requested int   `json:"requested"`
	Available int   `json:"available"`
}

// InsufficientStockError is returned when at least one line cannot be reserved.
type InsufficientStockError struct{ Shortages []Shortage }

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("insufficient stock for %d product(s)", len(e.Shortages))
}

// HTTPError converts the shortage into the 409 API error with details.
func (e *InsufficientStockError) HTTPError() *httpx.Error {
	return httpx.NewError(http.StatusConflict, CodeInsufficientStock, "Some items do not have enough stock.").WithDetails(e.Shortages)
}

// MergeLines sums duplicate product ids and sorts by product id (lock order).
func MergeLines(lines []Line) []Line {
	sum := map[int64]int{}
	for _, l := range lines {
		sum[l.ProductID] += l.Quantity
	}
	out := make([]Line, 0, len(sum))
	for id, q := range sum {
		out = append(out, Line{ProductID: id, Quantity: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProductID < out[j].ProductID })
	return out
}

func productIDs(lines []Line) []int64 {
	ids := make([]int64, len(lines))
	for i, l := range lines {
		ids[i] = l.ProductID
	}
	return ids
}

// lockStock locks the product rows in ascending id order and returns their stock.
func lockStock(ctx context.Context, tx pgx.Tx, ids []int64, includeArchived bool) (map[int64]int, error) {
	q := `SELECT id, stock_quantity FROM products WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id FOR UPDATE`
	if includeArchived {
		q = `SELECT id, stock_quantity FROM products WHERE id = ANY($1) ORDER BY id FOR UPDATE`
	}
	rows, err := tx.Query(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("lock products: %w", err)
	}
	defer rows.Close()
	stock := make(map[int64]int, len(ids))
	for rows.Next() {
		var id int64
		var qty int
		if err := rows.Scan(&id, &qty); err != nil {
			return nil, err
		}
		stock[id] = qty
	}
	return stock, rows.Err()
}

func applyChange(ctx context.Context, tx pgx.Tx, productID int64, change int, movement string, orderID, adminID *int64, note *string) (int, error) {
	var after int
	err := tx.QueryRow(ctx, `UPDATE products SET stock_quantity = stock_quantity + $2 WHERE id = $1 RETURNING stock_quantity`,
		productID, change).Scan(&after)
	if err != nil {
		return 0, fmt.Errorf("update stock: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO inventory_movements (product_id, order_id, admin_user_id, movement_type, quantity_change, stock_after, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, productID, orderID, adminID, movement, change, after, note)
	if err != nil {
		return 0, fmt.Errorf("insert movement: %w", err)
	}
	return after, nil
}

// ReserveForOrder decrements stock for every line of an order inside tx
// (PLAN §6.1 steps 3–6, stock part). Rows are locked with SELECT ... FOR UPDATE
// in ascending id order so concurrent orders cannot deadlock or oversell.
// If any line is short, nothing is changed and *InsufficientStockError is returned.
func ReserveForOrder(ctx context.Context, tx pgx.Tx, orderID int64, lines []Line) error {
	lines = MergeLines(lines)
	stock, err := lockStock(ctx, tx, productIDs(lines), false)
	if err != nil {
		return err
	}
	var short []Shortage
	for _, l := range lines {
		if avail := stock[l.ProductID]; avail < l.Quantity {
			short = append(short, Shortage{ProductID: l.ProductID, Requested: l.Quantity, Available: avail})
		}
	}
	if len(short) > 0 {
		return &InsufficientStockError{Shortages: short}
	}
	for _, l := range lines {
		if _, err := applyChange(ctx, tx, l.ProductID, -l.Quantity, MovementReserved, &orderID, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseForOrder returns an order's reserved stock exactly once (PLAN §6.5).
// The orders.stock_released_at guard makes a second call a no-op (returns false);
// the inventory_movements_order_once index is a second line of defence.
// It must run in the same transaction as the status change.
func ReleaseForOrder(ctx context.Context, tx pgx.Tx, orderID int64) (bool, error) {
	var id int64
	err := tx.QueryRow(ctx, `UPDATE orders SET stock_released_at = now() WHERE id = $1 AND stock_released_at IS NULL RETURNING id`, orderID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mark stock released: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT product_id, quantity FROM order_items WHERE order_id = $1 ORDER BY product_id`, orderID)
	if err != nil {
		return false, fmt.Errorf("load order items: %w", err)
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Line, error) {
		var l Line
		return l, row.Scan(&l.ProductID, &l.Quantity)
	})
	if err != nil {
		return false, fmt.Errorf("scan order items: %w", err)
	}
	if len(lines) == 0 {
		return true, nil
	}
	// Archived products still get their stock back.
	if _, err := lockStock(ctx, tx, productIDs(lines), true); err != nil {
		return false, err
	}
	for _, l := range lines {
		if _, err := applyChange(ctx, tx, l.ProductID, l.Quantity, MovementReleased, &orderID, nil, nil); err != nil {
			return false, err
		}
	}
	return true, nil
}

// RecordInitialStock writes the INITIAL_STOCK movement for a newly created product.
func RecordInitialStock(ctx context.Context, db database.DBTX, productID int64, qty int, adminID int64) error {
	if qty <= 0 {
		return nil
	}
	var admin *int64
	if adminID > 0 {
		admin = &adminID
	}
	_, err := db.Exec(ctx, `INSERT INTO inventory_movements (product_id, admin_user_id, movement_type, quantity_change, stock_after)
		VALUES ($1, $2, $3, $4, $4)`, productID, admin, MovementInitial, qty)
	if err != nil {
		return fmt.Errorf("insert initial stock movement: %w", err)
	}
	return nil
}
