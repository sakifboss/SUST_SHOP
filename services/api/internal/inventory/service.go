package inventory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// CodeNegativeStock is returned when an adjustment would make stock negative.
const CodeNegativeStock = "STOCK_WOULD_BE_NEGATIVE"

// AdjustRequest is the stock-adjustment body.
type AdjustRequest struct {
	QuantityChange int    `json:"quantity_change" validate:"ne=0,min=-100000,max=100000"`
	Note           string `json:"note" validate:"notblank,max=500"`
}

// AdjustResult is returned after an adjustment.
type AdjustResult struct {
	ProductID     int64    `json:"product_id"`
	StockQuantity int      `json:"stock_quantity"`
	Movement      Movement `json:"movement"`
}

// Movement is one ledger row (admin view).
type Movement struct {
	ID             int64     `json:"id"`
	MovementType   string    `json:"movement_type"`
	QuantityChange int       `json:"quantity_change"`
	StockAfter     int       `json:"stock_after"`
	Note           *string   `json:"note"`
	OrderNumber    *string   `json:"order_number"`
	AdminName      *string   `json:"admin_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// LowStockItem is a product at or below its threshold.
type LowStockItem struct {
	ID                int64   `json:"id"`
	Name              string  `json:"name"`
	Slug              string  `json:"slug"`
	SKU               *string `json:"sku"`
	StockQuantity     int     `json:"stock_quantity"`
	LowStockThreshold int     `json:"low_stock_threshold"`
	IsActive          bool    `json:"is_active"`
	PrimaryImageURL   *string `json:"primary_image_url"`
}

// Service implements the admin inventory endpoints.
type Service struct {
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewService creates the inventory service.
func NewService(pool *pgxpool.Pool, store storage.Storage) *Service {
	return &Service{pool: pool, store: store}
}

// Adjust applies a manual stock change (PLAN §6.7).
func (s *Service) Adjust(ctx context.Context, productID int64, req AdjustRequest) (*AdjustResult, error) {
	req.Note = strings.TrimSpace(req.Note)
	if fields := validate.Struct(req); fields != nil {
		return nil, httpx.Validation(fields)
	}
	var res AdjustResult
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		stock, err := lockStock(ctx, tx, []int64{productID}, false)
		if err != nil {
			return err
		}
		current, ok := stock[productID]
		if !ok {
			return httpx.NotFound()
		}
		if current+req.QuantityChange < 0 {
			return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeNegativeStock,
				Message: fmt.Sprintf("Stock cannot go below zero (current stock: %d).", current),
				Fields:  map[string]string{"quantity_change": "stock_would_be_negative"}}
		}
		admin := httpx.AdminID(ctx)
		var adminPtr *int64
		if admin > 0 {
			adminPtr = &admin
		}
		after, err := applyChange(ctx, tx, productID, req.QuantityChange, MovementManual, nil, adminPtr, &req.Note)
		if err != nil {
			return err
		}
		res = AdjustResult{ProductID: productID, StockQuantity: after}
		err = tx.QueryRow(ctx, `SELECT m.id, m.movement_type, m.quantity_change, m.stock_after, m.note, NULL::text, a.full_name, m.created_at
			FROM inventory_movements m LEFT JOIN admin_users a ON a.id = m.admin_user_id
			WHERE m.product_id = $1 ORDER BY m.id DESC LIMIT 1`, productID).
			Scan(&res.Movement.ID, &res.Movement.MovementType, &res.Movement.QuantityChange, &res.Movement.StockAfter,
				&res.Movement.Note, &res.Movement.OrderNumber, &res.Movement.AdminName, &res.Movement.CreatedAt)
		if err != nil {
			return fmt.Errorf("load movement: %w", err)
		}
		return audit.Write(ctx, tx, audit.ActionStockAdjust, audit.EntityProduct, productID, map[string]any{
			"quantity_change": req.QuantityChange, "stock_before": current, "stock_after": after, "note": req.Note,
		})
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Movements lists a product's ledger, newest first.
func (s *Service) Movements(ctx context.Context, productID int64, p httpx.Page) ([]Movement, int64, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1)`, productID).Scan(&exists); err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, httpx.NotFound()
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM inventory_movements WHERE product_id = $1`, productID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT m.id, m.movement_type, m.quantity_change, m.stock_after, m.note, o.order_number, a.full_name, m.created_at
		FROM inventory_movements m
		LEFT JOIN orders o ON o.id = m.order_id
		LEFT JOIN admin_users a ON a.id = m.admin_user_id
		WHERE m.product_id = $1
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT $2 OFFSET $3`, productID, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Movement, error) {
		var m Movement
		return m, row.Scan(&m.ID, &m.MovementType, &m.QuantityChange, &m.StockAfter, &m.Note, &m.OrderNumber, &m.AdminName, &m.CreatedAt)
	})
	return items, total, err
}

// LowStock lists non-archived products with stock at or below their threshold.
func (s *Service) LowStock(ctx context.Context, p httpx.Page) ([]LowStockItem, int64, error) {
	const where = `FROM products p WHERE p.deleted_at IS NULL AND p.stock_quantity <= p.low_stock_threshold`
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) `+where).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT p.id, p.name, p.slug, p.sku, p.stock_quantity, p.low_stock_threshold, p.is_active,
			(SELECT storage_key FROM product_images i WHERE i.product_id = p.id ORDER BY sort_order, id LIMIT 1) `+where+`
		ORDER BY p.stock_quantity, p.name, p.id LIMIT $1 OFFSET $2`, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (LowStockItem, error) {
		var it LowStockItem
		var key *string
		err := row.Scan(&it.ID, &it.Name, &it.Slug, &it.SKU, &it.StockQuantity, &it.LowStockThreshold, &it.IsActive, &key)
		if key != nil {
			u := s.store.PublicURL(*key)
			it.PrimaryImageURL = &u
		}
		return it, err
	})
	return items, total, err
}

// Handler exposes the inventory endpoints.
type Handler struct{ svc *Service }

// NewHandler creates the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Adjust handles POST /admin/products/{id}/stock-adjustments.
func (h *Handler) Adjust(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req AdjustRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := h.svc.Adjust(r.Context(), id, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Created(w, res)
}

// Movements handles GET /admin/products/{id}/stock-movements.
func (h *Handler) Movements(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := httpx.ParsePage(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items, total, err := h.svc.Movements(r.Context(), id, p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Paged(w, items, httpx.NewMeta(p, total))
}

// LowStock handles GET /admin/inventory/low-stock.
func (h *Handler) LowStock(w http.ResponseWriter, r *http.Request) {
	p, err := httpx.ParsePage(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items, total, err := h.svc.LowStock(r.Context(), p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Paged(w, items, httpx.NewMeta(p, total))
}

// IsInsufficientStock unwraps an *InsufficientStockError.
func IsInsufficientStock(err error) (*InsufficientStockError, bool) {
	var e *InsufficientStockError
	ok := errors.As(err, &e)
	return e, ok
}
