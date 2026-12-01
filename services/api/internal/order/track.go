package order

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
)

// TimelineEvent is a public timeline entry: status + time only (notes are internal).
type TimelineEvent struct {
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// TrackingPayment is the latest payment as the customer may see it.
type TrackingPayment struct {
	Status          string    `json:"status"`
	TransactionID   string    `json:"transaction_id"`
	AmountPaisa     int64     `json:"amount_paisa"`
	SubmittedAt     time.Time `json:"submitted_at"`
	RejectionReason *string   `json:"rejection_reason"`
}

// Tracking is the GET /orders/track/{token} response (PLAN §7). It never
// contains the full phone, admin notes, internal ids, IPs or screenshots.
type Tracking struct {
	OrderNumber         string                   `json:"order_number"`
	Status              string                   `json:"status"`
	CreatedAt           time.Time                `json:"created_at"`
	Timeline            []TimelineEvent          `json:"timeline"`
	Items               []OrderItem              `json:"items"`
	SubtotalPaisa       int64                    `json:"subtotal_paisa"`
	DeliveryChargePaisa int64                    `json:"delivery_charge_paisa"`
	TotalPaisa          int64                    `json:"total_paisa"`
	CustomerPhoneMasked string                   `json:"customer_phone_masked"`
	District            string                   `json:"district"`
	PaymentMethod       string                   `json:"payment_method"`
	Payment             *TrackingPayment         `json:"payment"`
	PaymentAccount      *settings.PaymentAccount `json:"payment_account"`
	PaymentDueAt        time.Time                `json:"payment_due_at"`
}

// errTrackingNotFound is the same for malformed and unknown tokens (no hints).
var errTrackingNotFound = httpx.NotFound()

// OrderIDByToken resolves a tracking token to the order id (404 if unknown or malformed).
// With lock=true the order row is locked FOR UPDATE.
func OrderIDByToken(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, token string, lock bool) (int64, error) {
	if !security.ValidTokenFormat(token) {
		return 0, errTrackingNotFound
	}
	sql := `SELECT id FROM orders WHERE tracking_token_hash = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	var id int64
	err := db.QueryRow(ctx, sql, security.HashToken(token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errTrackingNotFound
	}
	return id, err
}

// Track returns the public view of an order.
func (s *Service) Track(ctx context.Context, token string) (*Tracking, error) {
	id, err := OrderIDByToken(ctx, s.pool, token, false)
	if err != nil {
		return nil, err
	}
	var t Tracking
	var phone string
	err = s.pool.QueryRow(ctx, `SELECT order_number, status, created_at, subtotal_paisa, delivery_charge_paisa, total_paisa,
		customer_phone, district, payment_method, payment_due_at FROM orders WHERE id = $1`, id).
		Scan(&t.OrderNumber, &t.Status, &t.CreatedAt, &t.SubtotalPaisa, &t.DeliveryChargePaisa, &t.TotalPaisa,
			&phone, &t.District, &t.PaymentMethod, &t.PaymentDueAt)
	if err != nil {
		return nil, fmt.Errorf("load order: %w", err)
	}
	t.CustomerPhoneMasked = validate.MaskPhone(phone)

	rows, err := s.pool.Query(ctx, `SELECT to_status, created_at FROM order_status_events WHERE order_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	t.Timeline, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TimelineEvent, error) {
		var e TimelineEvent
		return e, row.Scan(&e.Status, &e.CreatedAt)
	})
	if err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx, `SELECT product_id, product_name, product_slug, product_image_key, unit_price_paisa, quantity, line_total_paisa
		FROM order_items WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	t.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderItem, error) {
		var it OrderItem
		var key *string
		err := row.Scan(&it.ProductID, &it.Name, &it.Slug, &key, &it.UnitPricePaisa, &it.Quantity, &it.LineTotalPaisa)
		if key != nil {
			u := s.store.PublicURL(*key)
			it.ImageURL = &u
		}
		return it, err
	})
	if err != nil {
		return nil, err
	}

	var p TrackingPayment
	err = s.pool.QueryRow(ctx, `SELECT status, transaction_id, amount_paisa, created_at, rejection_reason
		FROM payments WHERE order_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, id).
		Scan(&p.Status, &p.TransactionID, &p.AmountPaisa, &p.SubmittedAt, &p.RejectionReason)
	switch {
	case err == nil:
		t.Payment = &p
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}

	if t.Status == StatusPendingPayment {
		st, err := s.settings.Get(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		if acc, ok := st.Account(t.PaymentMethod); ok {
			t.PaymentAccount = &acc
		}
	}
	return &t, nil
}

// Track handles GET /orders/track/{tracking_token}.
func (h *Handler) Track(w http.ResponseWriter, r *http.Request) {
	t, err := h.svc.Track(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	httpx.OK(w, t)
}
