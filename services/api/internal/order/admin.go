package order

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// WithSiteURL sets the public site URL used to build tracking links.
func (s *Service) WithSiteURL(u string) *Service {
	s.siteURL = strings.TrimRight(u, "/")
	return s
}

// AdminOrderRow is a row of GET /admin/orders.
type AdminOrderRow struct {
	ID            int64     `json:"id"`
	OrderNumber   string    `json:"order_number"`
	Status        string    `json:"status"`
	CustomerName  string    `json:"customer_name"`
	CustomerPhone string    `json:"customer_phone"`
	District      string    `json:"district"`
	TotalPaisa    int64     `json:"total_paisa"`
	PaymentMethod string    `json:"payment_method"`
	PaymentStatus *string   `json:"payment_status"`
	ItemCount     int       `json:"item_count"`
	CreatedAt     time.Time `json:"created_at"`
}

// AdminOrderFilter is the parsed list query.
type AdminOrderFilter struct {
	Q      string
	Status string
	From   *time.Time // inclusive, start of a Dhaka day
	To     *time.Time // exclusive, start of the day after
	Page   httpx.Page
}

// ParseDhakaDate parses YYYY-MM-DD as the start of that day in Asia/Dhaka.
func ParseDhakaDate(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", s, dhaka)
}

// Dhaka returns the Asia/Dhaka location.
func Dhaka() *time.Location { return dhaka }

// ParseAdminOrderFilter reads q, status, from, to (YYYY-MM-DD, Dhaka days) and pagination.
func ParseAdminOrderFilter(r *http.Request) (AdminOrderFilter, error) {
	q := r.URL.Query()
	fields := map[string]string{}
	f := AdminOrderFilter{Q: strings.TrimSpace(q.Get("q")), Status: strings.TrimSpace(q.Get("status"))}
	if utf8.RuneCountInString(f.Q) > 100 {
		fields["q"] = "too_long"
	}
	if f.Status != "" {
		ok := false
		for _, s := range AllStatuses {
			ok = ok || s == f.Status
		}
		if !ok {
			fields["status"] = "invalid_choice"
		}
	}
	if v := q.Get("from"); v != "" {
		t, err := ParseDhakaDate(v)
		if err != nil {
			fields["from"] = "invalid_date"
		} else {
			f.From = &t
		}
	}
	if v := q.Get("to"); v != "" {
		t, err := ParseDhakaDate(v)
		if err != nil {
			fields["to"] = "invalid_date"
		} else {
			end := t.AddDate(0, 0, 1)
			f.To = &end
		}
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

// AdminList lists orders, newest first.
func (s *Service) AdminList(ctx context.Context, f AdminOrderFilter) ([]AdminOrderRow, int64, error) {
	where := []string{"TRUE"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Q != "" {
		like := arg("%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Q) + "%")
		cond := "o.order_number ILIKE " + like + " OR o.customer_name ILIKE " + like
		if phone, ok := validate.NormalizeBDPhone(f.Q); ok {
			cond += " OR o.customer_phone = " + arg(phone)
		} else if digits := strings.Trim(f.Q, " +-"); digits != "" && strings.Trim(digits, "0123456789") == "" {
			cond += " OR o.customer_phone LIKE " + arg("%"+digits+"%")
		}
		where = append(where, "("+cond+")")
	}
	if f.Status != "" {
		where = append(where, "o.status = "+arg(f.Status))
	}
	if f.From != nil {
		where = append(where, "o.created_at >= "+arg(*f.From))
	}
	if f.To != nil {
		where = append(where, "o.created_at < "+arg(*f.To))
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM orders o WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count orders: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT o.id, o.order_number, o.status, o.customer_name, o.customer_phone, o.district,
		o.total_paisa, o.payment_method,
		(SELECT p.status FROM payments p WHERE p.order_id = o.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1),
		(SELECT COALESCE(sum(quantity), 0) FROM order_items i WHERE i.order_id = o.id), o.created_at
		FROM orders o WHERE `+cond+` ORDER BY o.created_at DESC, o.id DESC LIMIT `+arg(f.Page.Limit())+` OFFSET `+arg(f.Page.Offset()), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list orders: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminOrderRow, error) {
		var o AdminOrderRow
		return o, row.Scan(&o.ID, &o.OrderNumber, &o.Status, &o.CustomerName, &o.CustomerPhone, &o.District, &o.TotalPaisa,
			&o.PaymentMethod, &o.PaymentStatus, &o.ItemCount, &o.CreatedAt)
	})
	return list, total, err
}

// AdminEvent is a timeline entry with internal details.
type AdminEvent struct {
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	ActorType  string    `json:"actor_type"`
	AdminName  *string   `json:"admin_name"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

// AdminPaymentRef is a payment shown on the order detail.
type AdminPaymentRef struct {
	ID              int64      `json:"id"`
	Method          string     `json:"method"`
	Status          string     `json:"status"`
	TransactionID   string     `json:"transaction_id"`
	SenderPhone     string     `json:"sender_phone"`
	AmountPaisa     int64      `json:"amount_paisa"`
	HasScreenshot   bool       `json:"has_screenshot"`
	RejectionReason *string    `json:"rejection_reason"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	ReviewerName    *string    `json:"reviewer_name"`
	CreatedAt       time.Time  `json:"created_at"`
}

// AdminOrder is GET /admin/orders/{id}.
type AdminOrder struct {
	ID                  int64             `json:"id"`
	OrderNumber         string            `json:"order_number"`
	Status              string            `json:"status"`
	PaymentMethod       string            `json:"payment_method"`
	CustomerName        string            `json:"customer_name"`
	CustomerPhone       string            `json:"customer_phone"`
	ShippingAddress     string            `json:"shipping_address"`
	District            string            `json:"district"`
	Area                *string           `json:"area"`
	CustomerNote        *string           `json:"customer_note"`
	SubtotalPaisa       int64             `json:"subtotal_paisa"`
	DeliveryChargePaisa int64             `json:"delivery_charge_paisa"`
	TotalPaisa          int64             `json:"total_paisa"`
	PaymentDueAt        time.Time         `json:"payment_due_at"`
	StockReleased       bool              `json:"stock_released"`
	CancelledAt         *time.Time        `json:"cancelled_at"`
	CancellationReason  *string           `json:"cancellation_reason"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
	Items               []OrderItem       `json:"items"`
	Payments            []AdminPaymentRef `json:"payments"`
	Timeline            []AdminEvent      `json:"timeline"`
	// NextStatuses are the statuses PATCH /status accepts right now.
	NextStatuses []string `json:"next_statuses"`
}

// AdminGet loads one order with items, payments and the full timeline.
func (s *Service) AdminGet(ctx context.Context, db database.DBTX, id int64) (*AdminOrder, error) {
	var o AdminOrder
	err := db.QueryRow(ctx, `SELECT id, order_number, status, payment_method, customer_name, customer_phone, shipping_address,
		district, area, customer_note, subtotal_paisa, delivery_charge_paisa, total_paisa, payment_due_at,
		stock_released_at IS NOT NULL, cancelled_at, cancellation_reason, created_at, updated_at FROM orders WHERE id = $1`, id).
		Scan(&o.ID, &o.OrderNumber, &o.Status, &o.PaymentMethod, &o.CustomerName, &o.CustomerPhone, &o.ShippingAddress,
			&o.District, &o.Area, &o.CustomerNote, &o.SubtotalPaisa, &o.DeliveryChargePaisa, &o.TotalPaisa, &o.PaymentDueAt,
			&o.StockReleased, &o.CancelledAt, &o.CancellationReason, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load order: %w", err)
	}
	rows, err := db.Query(ctx, `SELECT product_id, product_name, product_slug, product_image_key, unit_price_paisa, quantity, line_total_paisa
		FROM order_items WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	if o.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderItem, error) {
		var it OrderItem
		var key *string
		err := row.Scan(&it.ProductID, &it.Name, &it.Slug, &key, &it.UnitPricePaisa, &it.Quantity, &it.LineTotalPaisa)
		if key != nil {
			u := s.store.PublicURL(*key)
			it.ImageURL = &u
		}
		return it, err
	}); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, `SELECT p.id, p.method, p.status, p.transaction_id, p.sender_phone, p.amount_paisa,
		p.screenshot_key IS NOT NULL, p.rejection_reason, p.reviewed_at, a.full_name, p.created_at
		FROM payments p LEFT JOIN admin_users a ON a.id = p.reviewed_by WHERE p.order_id = $1 ORDER BY p.created_at DESC, p.id DESC`, id)
	if err != nil {
		return nil, err
	}
	if o.Payments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminPaymentRef, error) {
		var p AdminPaymentRef
		return p, row.Scan(&p.ID, &p.Method, &p.Status, &p.TransactionID, &p.SenderPhone, &p.AmountPaisa, &p.HasScreenshot,
			&p.RejectionReason, &p.ReviewedAt, &p.ReviewerName, &p.CreatedAt)
	}); err != nil {
		return nil, err
	}
	rows, err = db.Query(ctx, `SELECT e.from_status, e.to_status, e.actor_type, a.full_name, e.note, e.created_at
		FROM order_status_events e LEFT JOIN admin_users a ON a.id = e.admin_user_id WHERE e.order_id = $1 ORDER BY e.created_at, e.id`, id)
	if err != nil {
		return nil, err
	}
	if o.Timeline, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminEvent, error) {
		var e AdminEvent
		return e, row.Scan(&e.FromStatus, &e.ToStatus, &e.ActorType, &e.AdminName, &e.Note, &e.CreatedAt)
	}); err != nil {
		return nil, err
	}
	o.NextStatuses = NextStatuses(o.Status, ActorAdmin)
	return &o, nil
}

// StatusRequest is the PATCH /admin/orders/{id}/status body.
type StatusRequest struct {
	Status string  `json:"status" validate:"required"`
	Note   *string `json:"note" validate:"omitempty,max=500"`
}

// CodeReasonRequired is returned when cancelling without a reason.
const CodeReasonRequired = "REASON_REQUIRED"

// ChangeStatus applies an admin status change (PLAN §6.4). Cancelling releases
// stock exactly once in the same transaction and requires a reason.
func (s *Service) ChangeStatus(ctx context.Context, id int64, req StatusRequest) (*AdminOrder, error) {
	req.Note = trimPtr(req.Note)
	if fields := validate.Struct(req); fields != nil {
		return nil, httpx.Validation(fields)
	}
	if req.Status == StatusCancelled && req.Note == nil {
		return nil, &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeReasonRequired,
			Message: "Please write why the order is cancelled.", Fields: map[string]string{"note": "required"}}
	}
	var out *AdminOrder
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var from string
		err := tx.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, id).Scan(&from)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		adminID := httpx.AdminID(ctx)
		if err := Transition(ctx, tx, id, from, req.Status, ActorAdmin, adminID, req.Note); err != nil {
			return err
		}
		released := false
		if ReleasesStock(req.Status) {
			if released, err = inventory.ReleaseForOrder(ctx, tx, id); err != nil {
				return err
			}
		}
		if req.Status == StatusCancelled {
			// A payment still waiting for review can never be reviewed after cancellation: close it.
			if _, err := tx.Exec(ctx, `UPDATE payments SET status = 'REJECTED', reviewed_by = $2, reviewed_at = now(),
				rejection_reason = 'Order cancelled: ' || $3 WHERE order_id = $1 AND status = 'PENDING_VERIFICATION'`,
				id, adminID, *req.Note); err != nil {
				return fmt.Errorf("close pending payment: %w", err)
			}
		}
		if err := audit.Write(ctx, tx, audit.ActionOrderStatusChange, audit.EntityOrder, id, map[string]any{
			"from": from, "to": req.Status, "note": req.Note, "stock_released": released,
		}); err != nil {
			return err
		}
		out, err = s.AdminGet(ctx, tx, id)
		return err
	})
	return out, err
}

// TrackingLink is returned when a new tracking link is generated.
type TrackingLink struct {
	TrackingToken string `json:"tracking_token"`
	TrackingURL   string `json:"tracking_url"`
}

// RegenerateTrackingLink replaces the tracking token; the old link stops working.
func (s *Service) RegenerateTrackingLink(ctx context.Context, id int64) (*TrackingLink, error) {
	token, err := security.NewToken()
	if err != nil {
		return nil, err
	}
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE orders SET tracking_token_hash = $2 WHERE id = $1`, id, security.HashToken(token))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.NotFound()
		}
		return audit.Write(ctx, tx, audit.ActionOrderTrackingLinkRegen, audit.EntityOrder, id, nil)
	})
	if err != nil {
		return nil, err
	}
	return &TrackingLink{TrackingToken: token, TrackingURL: s.siteURL + "/order/track/" + token}, nil
}

// ---- handlers ----

// AdminList handles GET /admin/orders.
func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	f, err := ParseAdminOrderFilter(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.AdminList(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Paged(w, list, httpx.NewMeta(f.Page, total))
}

// AdminGet handles GET /admin/orders/{id}.
func (h *Handler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	o, err := h.svc.AdminGet(r.Context(), h.svc.pool, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, o)
}

// AdminChangeStatus handles PATCH /admin/orders/{id}/status.
func (h *Handler) AdminChangeStatus(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req StatusRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	o, err := h.svc.ChangeStatus(r.Context(), id, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, o)
}

// AdminTrackingLink handles POST /admin/orders/{id}/tracking-link.
func (h *Handler) AdminTrackingLink(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	l, err := h.svc.RegenerateTrackingLink(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, l)
}
