package order

import (
	"context"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
)

// Order statuses (match the CHECK constraint; PLAN §6.4).
const (
	StatusPendingPayment   = "PENDING_PAYMENT"
	StatusPaymentSubmitted = "PAYMENT_SUBMITTED"
	StatusPaymentVerified  = "PAYMENT_VERIFIED"
	StatusConfirmed        = "CONFIRMED"
	StatusProcessing       = "PROCESSING"
	StatusShipped          = "SHIPPED"
	StatusDelivered        = "DELIVERED"
	StatusCancelled        = "CANCELLED"
	StatusPaymentRejected  = "PAYMENT_REJECTED"
)

// AllStatuses lists every order status.
var AllStatuses = []string{
	StatusPendingPayment, StatusPaymentSubmitted, StatusPaymentVerified, StatusConfirmed, StatusProcessing,
	StatusShipped, StatusDelivered, StatusCancelled, StatusPaymentRejected,
}

// Actor says who (or which flow) causes a transition.
type Actor string

const (
	// ActorCustomer is the customer submitting a payment.
	ActorCustomer Actor = "CUSTOMER"
	// ActorAdmin is an admin using PATCH /admin/orders/{id}/status.
	ActorAdmin Actor = "ADMIN"
	// ActorAdminPayment is an admin verifying or rejecting a payment (payment endpoints).
	ActorAdminPayment Actor = "ADMIN_PAYMENT"
	// ActorSystem is the unpaid-order expiry job.
	ActorSystem Actor = "SYSTEM"
)

// ActorType maps an Actor to the order_status_events.actor_type column value.
func (a Actor) ActorType() string {
	switch a {
	case ActorCustomer:
		return "CUSTOMER"
	case ActorSystem:
		return "SYSTEM"
	default:
		return "ADMIN"
	}
}

type edge struct{ from, to string }

// transitions is the full status machine (PLAN §6.4). Payment-driven moves
// (→ PAYMENT_VERIFIED / PAYMENT_REJECTED) are only allowed for ActorAdminPayment,
// so PATCH /admin/orders/{id}/status (ActorAdmin) can never fake them.
var transitions = map[edge][]Actor{
	{StatusPendingPayment, StatusPaymentSubmitted}: {ActorCustomer},
	{StatusPendingPayment, StatusCancelled}:        {ActorAdmin, ActorSystem},

	{StatusPaymentSubmitted, StatusPaymentVerified}: {ActorAdminPayment},
	{StatusPaymentSubmitted, StatusPaymentRejected}: {ActorAdminPayment},
	{StatusPaymentSubmitted, StatusCancelled}:       {ActorAdmin},

	{StatusPaymentVerified, StatusConfirmed}: {ActorAdmin, ActorAdminPayment},
	{StatusPaymentVerified, StatusCancelled}: {ActorAdmin},

	{StatusConfirmed, StatusProcessing}: {ActorAdmin},
	{StatusConfirmed, StatusCancelled}:  {ActorAdmin},

	{StatusProcessing, StatusShipped}:   {ActorAdmin},
	{StatusProcessing, StatusCancelled}: {ActorAdmin},

	{StatusShipped, StatusDelivered}: {ActorAdmin},
}

// CanTransition reports whether actor may move an order from one status to another.
// It is a pure function of the table above.
func CanTransition(from, to string, actor Actor) bool {
	for _, a := range transitions[edge{from, to}] {
		if a == actor {
			return true
		}
	}
	return false
}

// NextStatuses lists the statuses actor may move an order to from status.
func NextStatuses(from string, actor Actor) []string {
	out := []string{}
	for _, to := range AllStatuses {
		if CanTransition(from, to, actor) {
			out = append(out, to)
		}
	}
	return out
}

// IsTerminal reports whether no further transitions exist.
func IsTerminal(status string) bool {
	return status == StatusDelivered || status == StatusCancelled || status == StatusPaymentRejected
}

// ReleasesStock reports whether entering this status gives reserved stock back.
func ReleasesStock(to string) bool { return to == StatusCancelled || to == StatusPaymentRejected }

// CodeInvalidTransition is the 409 code for forbidden status changes.
const CodeInvalidTransition = "INVALID_STATUS_TRANSITION"

// ErrInvalidTransition is returned when the table or the conditional UPDATE refuses a change.
func ErrInvalidTransition(from, to string) *httpx.Error {
	return httpx.NewError(http.StatusConflict, CodeInvalidTransition,
		fmt.Sprintf("An order in status %s cannot change to %s.", from, to))
}

// Transition moves an order inside tx: it checks the table, runs the conditional
// UPDATE ... WHERE status = $from (zero rows → 409, golden rule 5) and records
// the status event. Cancellation fields are set when entering CANCELLED.
func Transition(ctx context.Context, tx pgx.Tx, orderID int64, from, to string, actor Actor, adminID int64, note *string) error {
	if !CanTransition(from, to, actor) {
		return ErrInvalidTransition(from, to)
	}
	var tag interface{ RowsAffected() int64 }
	var err error
	if to == StatusCancelled {
		tag, err = tx.Exec(ctx, `UPDATE orders SET status = $3, cancelled_at = now(), cancellation_reason = $4
			WHERE id = $1 AND status = $2`, orderID, from, to, note)
	} else {
		tag, err = tx.Exec(ctx, `UPDATE orders SET status = $3 WHERE id = $1 AND status = $2`, orderID, from, to)
	}
	if err != nil {
		return fmt.Errorf("update order status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidTransition(from, to)
	}
	return InsertStatusEvent(ctx, tx, orderID, &from, to, actor, adminID, note)
}

// InsertStatusEvent appends to the order timeline. Notes are internal (never shown publicly).
func InsertStatusEvent(ctx context.Context, db database.DBTX, orderID int64, from *string, to string, actor Actor, adminID int64, note *string) error {
	var admin *int64
	if adminID > 0 {
		admin = &adminID
	}
	_, err := db.Exec(ctx, `INSERT INTO order_status_events (order_id, from_status, to_status, actor_type, admin_user_id, note)
		VALUES ($1, $2, $3, $4, $5, $6)`, orderID, from, to, actor.ActorType(), admin, note)
	if err != nil {
		return fmt.Errorf("insert status event: %w", err)
	}
	return nil
}
