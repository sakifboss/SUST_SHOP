// Package payment handles manual bKash / Nagad payments: customer submission
// (TrxID, sender, amount, optional screenshot) and admin review.
// A payment is never verified automatically (golden rule 3).
package payment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
)

// Payment statuses.
const (
	StatusPendingVerification = "PENDING_VERIFICATION"
	StatusVerified            = "VERIFIED"
	StatusRejected            = "REJECTED"
)

// Error codes.
const (
	CodeDuplicateTransaction    = "DUPLICATE_TRANSACTION"
	CodeOrderNotAwaitingPayment = "ORDER_NOT_AWAITING_PAYMENT"
	CodePaymentDeadlinePassed   = "PAYMENT_DEADLINE_PASSED"
)

// MaxAmountPaisa guards against absurd input (৳1,000,000,000).
const MaxAmountPaisa = 100_000_000_000

var trxRe = regexp.MustCompile(`^[A-Z0-9]{6,20}$`)

// SubmitRequest is the parsed multipart form.
type SubmitRequest struct {
	TransactionID string
	SenderPhone   string
	AmountPaisa   int64
	Screenshot    *storage.ValidatedImage
}

// Submitted is the response after a successful submission.
type Submitted struct {
	OrderNumber   string    `json:"order_number"`
	OrderStatus   string    `json:"order_status"`
	PaymentStatus string    `json:"payment_status"`
	TransactionID string    `json:"transaction_id"`
	AmountPaisa   int64     `json:"amount_paisa"`
	SubmittedAt   time.Time `json:"submitted_at"`
}

// Service implements payments.
type Service struct {
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewService creates the payment service.
func NewService(pool *pgxpool.Pool, store storage.Storage) *Service {
	return &Service{pool: pool, store: store}
}

// NormalizeTransactionID trims and uppercases a TrxID (PLAN §6.2).
func NormalizeTransactionID(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), ""))
}

// ParseSubmitForm validates the text fields of a submission.
func ParseSubmitForm(r *http.Request) (SubmitRequest, map[string]string) {
	fields := map[string]string{}
	req := SubmitRequest{TransactionID: NormalizeTransactionID(httpx.FormValue(r, "transaction_id"))}
	if req.TransactionID == "" {
		fields["transaction_id"] = "required"
	} else if !trxRe.MatchString(req.TransactionID) {
		fields["transaction_id"] = "invalid_transaction_id"
	}
	if phone, ok := validate.NormalizeBDPhone(httpx.FormValue(r, "sender_phone")); ok {
		req.SenderPhone = phone
	} else if httpx.FormValue(r, "sender_phone") == "" {
		fields["sender_phone"] = "required"
	} else {
		fields["sender_phone"] = "invalid_bd_phone"
	}
	amount, err := strconv.ParseInt(httpx.FormValue(r, "amount_paisa"), 10, 64)
	switch {
	case httpx.FormValue(r, "amount_paisa") == "":
		fields["amount_paisa"] = "required"
	case err != nil:
		fields["amount_paisa"] = "invalid_integer"
	case amount <= 0:
		fields["amount_paisa"] = "too_small"
	case amount > MaxAmountPaisa:
		fields["amount_paisa"] = "too_large"
	}
	req.AmountPaisa = amount
	return req, fields
}

// Submit records a customer payment for the order behind token (PLAN §6.2).
// The screenshot is stored privately first; the payment row, the order status
// change and the status event are written in one transaction.
func (s *Service) Submit(ctx context.Context, token string, req SubmitRequest) (*Submitted, error) {
	// Resolve the token before touching storage, so unknown tokens cost nothing.
	if _, err := order.OrderIDByToken(ctx, s.pool, token, false); err != nil {
		return nil, err
	}
	var key *string
	if req.Screenshot != nil {
		k := storage.NewKey("payments", req.Screenshot.Ext, time.Now())
		if err := s.store.Put(ctx, storage.Private, k, bytes.NewReader(req.Screenshot.Data)); err != nil {
			return nil, httpx.Internal(err)
		}
		key = &k
	}

	var out Submitted
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := order.OrderIDByToken(ctx, tx, token, true)
		if err != nil {
			return err
		}
		var status, method string
		var due time.Time
		if err := tx.QueryRow(ctx, `SELECT order_number, status, payment_method, payment_due_at FROM orders WHERE id = $1`, id).
			Scan(&out.OrderNumber, &status, &method, &due); err != nil {
			return err
		}
		if status != order.StatusPendingPayment {
			return httpx.Conflict(CodeOrderNotAwaitingPayment, "This order is not waiting for a payment.")
		}
		if time.Now().After(due) {
			return httpx.Conflict(CodePaymentDeadlinePassed, "The payment deadline for this order has passed. Please contact us.")
		}
		err = tx.QueryRow(ctx, `INSERT INTO payments (order_id, method, transaction_id, sender_phone, amount_paisa, screenshot_key, submitted_ip)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING status, created_at`,
			id, method, req.TransactionID, req.SenderPhone, req.AmountPaisa, key, httpx.ClientIPPtr(ctx)).
			Scan(&out.PaymentStatus, &out.SubmittedAt)
		switch {
		case database.IsUniqueViolation(err, "payments_transaction_key"):
			return &httpx.Error{Status: http.StatusConflict, Code: CodeDuplicateTransaction,
				Message: "This transaction ID was already used.", Fields: map[string]string{"transaction_id": "already_used"}}
		case database.IsUniqueViolation(err, "payments_one_live_per_order"):
			return httpx.Conflict(CodeOrderNotAwaitingPayment, "A payment was already submitted for this order.")
		case err != nil:
			return fmt.Errorf("insert payment: %w", err)
		}
		if err := order.Transition(ctx, tx, id, order.StatusPendingPayment, order.StatusPaymentSubmitted, order.ActorCustomer, 0, nil); err != nil {
			return err
		}
		out.OrderStatus = order.StatusPaymentSubmitted
		out.TransactionID = req.TransactionID
		out.AmountPaisa = req.AmountPaisa
		return nil
	})
	if err != nil {
		if key != nil {
			_ = s.store.Delete(context.WithoutCancel(ctx), storage.Private, *key)
		}
		return nil, err
	}
	return &out, nil
}

// Handler exposes payment endpoints.
type Handler struct{ svc *Service }

// NewHandler creates the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Submit handles POST /orders/{tracking_token}/payment (multipart/form-data).
func (h *Handler) Submit(w http.ResponseWriter, r *http.Request) {
	if err := httpx.ParseMultipart(w, r); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	req, fields := ParseSubmitForm(r)
	if len(fields) > 0 {
		httpx.WriteError(w, r, httpx.Validation(fields))
		return
	}
	switch files := httpx.FormFiles(r, "screenshot"); len(files) {
	case 0:
	case 1:
		img, err := storage.ValidateUpload(files[0])
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		req.Screenshot = img
	default:
		httpx.WriteError(w, r, httpx.Validation(map[string]string{"screenshot": "too_many"}))
		return
	}
	out, err := h.svc.Submit(r.Context(), chi.URLParam(r, "token"), req)
	if err != nil {
		var he *httpx.Error
		if errors.As(err, &he) && he.Status == http.StatusNotFound {
			httpx.WriteError(w, r, httpx.NotFound())
			return
		}
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.Created(w, out)
}
