package payment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// Review error codes.
const (
	CodeAmountMismatch    = "AMOUNT_MISMATCH"
	CodePaymentNotPending = "PAYMENT_NOT_PENDING"
)

// AdminPayment is the admin view of a payment.
type AdminPayment struct {
	ID              int64      `json:"id"`
	OrderID         int64      `json:"order_id"`
	OrderNumber     string     `json:"order_number"`
	OrderStatus     string     `json:"order_status"`
	OrderTotalPaisa int64      `json:"order_total_paisa"`
	CustomerName    string     `json:"customer_name"`
	CustomerPhone   string     `json:"customer_phone"`
	Method          string     `json:"method"`
	TransactionID   string     `json:"transaction_id"`
	SenderPhone     string     `json:"sender_phone"`
	AmountPaisa     int64      `json:"amount_paisa"`
	AmountMatches   bool       `json:"amount_matches"`
	Status          string     `json:"status"`
	HasScreenshot   bool       `json:"has_screenshot"`
	ScreenshotURL   *string    `json:"screenshot_url"`
	RejectionReason *string    `json:"rejection_reason"`
	AdminNote       *string    `json:"admin_note"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	ReviewerName    *string    `json:"reviewer_name"`
	CreatedAt       time.Time  `json:"created_at"`
}

const adminPaymentSelect = `SELECT p.id, o.id, o.order_number, o.status, o.total_paisa, o.customer_name, o.customer_phone,
	p.method, p.transaction_id, p.sender_phone, p.amount_paisa, p.status, p.screenshot_key IS NOT NULL,
	p.rejection_reason, p.admin_note, p.reviewed_at, a.full_name, p.created_at
	FROM payments p JOIN orders o ON o.id = p.order_id LEFT JOIN admin_users a ON a.id = p.reviewed_by`

func scanAdminPayment(row pgx.Row) (AdminPayment, error) {
	var p AdminPayment
	err := row.Scan(&p.ID, &p.OrderID, &p.OrderNumber, &p.OrderStatus, &p.OrderTotalPaisa, &p.CustomerName, &p.CustomerPhone,
		&p.Method, &p.TransactionID, &p.SenderPhone, &p.AmountPaisa, &p.Status, &p.HasScreenshot,
		&p.RejectionReason, &p.AdminNote, &p.ReviewedAt, &p.ReviewerName, &p.CreatedAt)
	p.AmountMatches = p.AmountPaisa == p.OrderTotalPaisa
	if p.HasScreenshot {
		u := fmt.Sprintf("/api/v1/admin/payments/%d/screenshot", p.ID)
		p.ScreenshotURL = &u
	}
	return p, err
}

// AdminList lists payments by status (oldest pending first, others newest first).
func (s *Service) AdminList(ctx context.Context, status string, page httpx.Page) ([]AdminPayment, int64, error) {
	where, order := "TRUE", "p.created_at DESC, p.id DESC"
	args := []any{}
	if status != "" {
		args = append(args, status)
		where = "p.status = $1"
		if status == StatusPendingVerification {
			order = "p.created_at ASC, p.id ASC"
		}
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM payments p WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, page.Limit(), page.Offset())
	rows, err := s.pool.Query(ctx, adminPaymentSelect+` WHERE `+where+` ORDER BY `+order+
		fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminPayment, error) { return scanAdminPayment(row) })
	return list, total, err
}

// AdminGet loads one payment.
func (s *Service) AdminGet(ctx context.Context, db database.DBTX, id int64) (*AdminPayment, error) {
	p, err := scanAdminPayment(db.QueryRow(ctx, adminPaymentSelect+` WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// Screenshot opens the private screenshot of a payment.
func (s *Service) Screenshot(ctx context.Context, id int64) (io.ReadSeekCloser, string, error) {
	var key *string
	err := s.pool.QueryRow(ctx, `SELECT screenshot_key FROM payments WHERE id = $1`, id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && key == nil) {
		return nil, "", httpx.NotFound()
	}
	if err != nil {
		return nil, "", err
	}
	f, err := s.store.Open(ctx, storage.Private, *key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, "", httpx.NotFound()
	}
	if err != nil {
		return nil, "", httpx.Internal(err)
	}
	return f, storage.MimeForKey(*key), nil
}

// VerifyRequest is the verify body (PLAN §6.3).
type VerifyRequest struct {
	Note                      *string `json:"note" validate:"omitempty,max=500"`
	ConfirmOrder              bool    `json:"confirm_order"`
	AcknowledgeAmountMismatch bool    `json:"acknowledge_amount_mismatch"`
}

// RejectRequest is the reject body; a reason is required (shown to the customer).
type RejectRequest struct {
	Reason string  `json:"reason" validate:"min=3,max=500"`
	Note   *string `json:"note" validate:"omitempty,max=500"`
}

type lockedPayment struct {
	orderID     int64
	status      string
	orderStatus string
	amount      int64
	total       int64
	trx         string
}

// lockForReview locks the order row, then the payment row (consistent order with Submit).
func lockForReview(ctx context.Context, tx pgx.Tx, id int64) (*lockedPayment, error) {
	var lp lockedPayment
	err := tx.QueryRow(ctx, `SELECT order_id FROM payments WHERE id = $1`, id).Scan(&lp.orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound()
	}
	if err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT status, total_paisa FROM orders WHERE id = $1 FOR UPDATE`, lp.orderID).Scan(&lp.orderStatus, &lp.total); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT status, amount_paisa, transaction_id FROM payments WHERE id = $1 FOR UPDATE`, id).
		Scan(&lp.status, &lp.amount, &lp.trx); err != nil {
		return nil, err
	}
	if lp.status != StatusPendingVerification {
		return nil, httpx.Conflict(CodePaymentNotPending, "This payment was already reviewed.")
	}
	return &lp, nil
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

// Verify marks a payment VERIFIED after the admin checked it in their own
// bKash/Nagad account; the order moves to PAYMENT_VERIFIED (and CONFIRMED if asked).
func (s *Service) Verify(ctx context.Context, id int64, req VerifyRequest) (*AdminPayment, error) {
	req.Note = trimPtr(req.Note)
	if fields := validate.Struct(req); fields != nil {
		return nil, httpx.Validation(fields)
	}
	var out *AdminPayment
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		lp, err := lockForReview(ctx, tx, id)
		if err != nil {
			return err
		}
		if lp.amount != lp.total && !req.AcknowledgeAmountMismatch {
			return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeAmountMismatch,
				Message: "The paid amount is different from the order total. Confirm that you checked it.",
				Extra:   map[string]any{"amount_paisa": lp.amount, "order_total_paisa": lp.total}}
		}
		adminID := httpx.AdminID(ctx)
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2, reviewed_by = $3, reviewed_at = now(), admin_note = $4
			WHERE id = $1 AND status = $5`, id, StatusVerified, adminID, req.Note, StatusPendingVerification); err != nil {
			return fmt.Errorf("verify payment: %w", err)
		}
		if err := order.Transition(ctx, tx, lp.orderID, lp.orderStatus, order.StatusPaymentVerified, order.ActorAdminPayment, adminID, req.Note); err != nil {
			return err
		}
		if req.ConfirmOrder {
			if err := order.Transition(ctx, tx, lp.orderID, order.StatusPaymentVerified, order.StatusConfirmed, order.ActorAdminPayment, adminID, nil); err != nil {
				return err
			}
		}
		if err := audit.Write(ctx, tx, audit.ActionPaymentVerify, audit.EntityPayment, id, map[string]any{
			"order_id": lp.orderID, "transaction_id": lp.trx, "amount_paisa": lp.amount, "order_total_paisa": lp.total,
			"amount_mismatch_acknowledged": lp.amount != lp.total, "confirm_order": req.ConfirmOrder,
		}); err != nil {
			return err
		}
		out, err = s.AdminGet(ctx, tx, id)
		return err
	})
	return out, err
}

// Reject marks a payment REJECTED, moves the order to PAYMENT_REJECTED (terminal)
// and releases its stock exactly once, all in one transaction.
func (s *Service) Reject(ctx context.Context, id int64, req RejectRequest) (*AdminPayment, error) {
	req.Reason = strings.TrimSpace(req.Reason)
	req.Note = trimPtr(req.Note)
	if fields := validate.Struct(req); fields != nil {
		if fields["reason"] == "too_short" && req.Reason == "" {
			fields["reason"] = "required"
		}
		return nil, httpx.Validation(fields)
	}
	var out *AdminPayment
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		lp, err := lockForReview(ctx, tx, id)
		if err != nil {
			return err
		}
		adminID := httpx.AdminID(ctx)
		if _, err := tx.Exec(ctx, `UPDATE payments SET status = $2, reviewed_by = $3, reviewed_at = now(), rejection_reason = $4, admin_note = $5
			WHERE id = $1 AND status = $6`, id, StatusRejected, adminID, req.Reason, req.Note, StatusPendingVerification); err != nil {
			return fmt.Errorf("reject payment: %w", err)
		}
		if err := order.Transition(ctx, tx, lp.orderID, lp.orderStatus, order.StatusPaymentRejected, order.ActorAdminPayment, adminID, &req.Reason); err != nil {
			return err
		}
		released, err := inventory.ReleaseForOrder(ctx, tx, lp.orderID)
		if err != nil {
			return err
		}
		if err := audit.Write(ctx, tx, audit.ActionPaymentReject, audit.EntityPayment, id, map[string]any{
			"order_id": lp.orderID, "transaction_id": lp.trx, "reason": req.Reason, "stock_released": released,
		}); err != nil {
			return err
		}
		out, err = s.AdminGet(ctx, tx, id)
		return err
	})
	return out, err
}

// ---- handlers ----

// AdminList handles GET /admin/payments?status=.
func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	switch status {
	case "", StatusPendingVerification, StatusVerified, StatusRejected:
	default:
		httpx.WriteError(w, r, httpx.Validation(map[string]string{"status": "invalid_choice"}))
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	list, total, err := h.svc.AdminList(r.Context(), status, page)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Paged(w, list, httpx.NewMeta(page, total))
}

// AdminGet handles GET /admin/payments/{id}.
func (h *Handler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := h.svc.AdminGet(r.Context(), h.svc.pool, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, p)
}

// AdminScreenshot handles GET /admin/payments/{id}/screenshot (private file, never cached).
func (h *Handler) AdminScreenshot(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	f, mime, err := h.svc.Screenshot(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	defer f.Close()
	hd := w.Header()
	hd.Set("Content-Type", mime)
	hd.Set("Cache-Control", "no-store, private")
	hd.Set("Content-Disposition", "inline")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, f)
}

// AdminVerify handles POST /admin/payments/{id}/verify.
func (h *Handler) AdminVerify(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req VerifyRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := h.svc.Verify(r.Context(), id, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, p)
}

// AdminReject handles POST /admin/payments/{id}/reject.
func (h *Handler) AdminReject(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req RejectRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := h.svc.Reject(r.Context(), id, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, p)
}
