package order

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/security"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
)

// Error codes.
const (
	CodeOrderAlreadyPlaced  = "ORDER_ALREADY_PLACED"
	CodeProductUnavailable  = "PRODUCT_UNAVAILABLE"
	CodeStoreClosed         = "STORE_CLOSED"
	CodeIdempotencyRequired = "IDEMPOTENCY_KEY_REQUIRED"
)

// CreateRequest is the POST /orders body (PLAN §6.1). Prices are never accepted.
type CreateRequest struct {
	Items           []ItemRequest `json:"items" validate:"required,min=1,max=50,dive"`
	CustomerName    string        `json:"customer_name" validate:"min=2,max=100"`
	CustomerPhone   string        `json:"customer_phone" validate:"required,bdphone"`
	ShippingAddress string        `json:"shipping_address" validate:"min=10,max=500"`
	District        string        `json:"district" validate:"required,district"`
	Area            *string       `json:"area" validate:"omitempty,max=100"`
	CustomerNote    *string       `json:"customer_note" validate:"omitempty,max=500"`
	PaymentMethod   string        `json:"payment_method" validate:"required,oneof=BKASH NAGAD"`
}

// OrderItem is a line in order responses.
type OrderItem struct {
	ProductID      int64   `json:"product_id"`
	Name           string  `json:"name"`
	Slug           string  `json:"slug"`
	ImageURL       *string `json:"image_url"`
	UnitPricePaisa int64   `json:"unit_price_paisa"`
	Quantity       int     `json:"quantity"`
	LineTotalPaisa int64   `json:"line_total_paisa"`
}

// Created is the 201 response. tracking_token is returned only here, once.
type Created struct {
	OrderNumber         string                  `json:"order_number"`
	TrackingToken       string                  `json:"tracking_token"`
	Status              string                  `json:"status"`
	SubtotalPaisa       int64                   `json:"subtotal_paisa"`
	DeliveryChargePaisa int64                   `json:"delivery_charge_paisa"`
	TotalPaisa          int64                   `json:"total_paisa"`
	PaymentMethod       string                  `json:"payment_method"`
	PaymentAccount      settings.PaymentAccount `json:"payment_account"`
	PaymentDueAt        time.Time               `json:"payment_due_at"`
	Items               []OrderItem             `json:"items"`
}

// Crockford base32 without I, L, O, U (PLAN §5).
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var dhaka = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		return time.FixedZone("Asia/Dhaka", 6*60*60)
	}
	return loc
}()

// NewOrderNumber returns ORD-YYMMDD-XXXXXX (date in Asia/Dhaka, 6 random Crockford chars).
func NewOrderNumber(now time.Time) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = crockford[int(b[i])%len(crockford)]
	}
	return "ORD-" + now.In(dhaka).Format("060102") + "-" + string(b)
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

func (req *CreateRequest) normalize() map[string]string {
	req.CustomerName = strings.Join(strings.Fields(req.CustomerName), " ")
	req.ShippingAddress = strings.TrimSpace(req.ShippingAddress)
	req.District = strings.TrimSpace(req.District)
	req.PaymentMethod = strings.ToUpper(strings.TrimSpace(req.PaymentMethod))
	req.Area = trimPtr(req.Area)
	req.CustomerNote = trimPtr(req.CustomerNote)
	fields := validate.Struct(req)
	if fields == nil {
		fields = map[string]string{}
	}
	validateItems(req.Items, fields)
	if phone, ok := validate.NormalizeBDPhone(req.CustomerPhone); ok {
		req.CustomerPhone = phone
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// existingOrderNumber returns the order already created with this idempotency key.
func (s *Service) existingOrderNumber(ctx context.Context, key uuid.UUID) (string, error) {
	var num string
	err := s.pool.QueryRow(ctx, `SELECT order_number FROM orders WHERE idempotency_key = $1`, key).Scan(&num)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return num, err
}

func alreadyPlaced(num string) error {
	return httpx.Conflict(CodeOrderAlreadyPlaced, "This order was already placed.").WithExtra("order_number", num)
}

// Create places an order (PLAN §6.1). Everything happens in one transaction:
// lock products in id order, check availability and stock, price from the
// database, insert order + item snapshots, reserve stock, record the event.
func (s *Service) Create(ctx context.Context, key uuid.UUID, req CreateRequest) (*Created, error) {
	if fields := req.normalize(); fields != nil {
		return nil, httpx.Validation(fields)
	}
	if num, err := s.existingOrderNumber(ctx, key); err != nil {
		return nil, err
	} else if num != "" {
		return nil, alreadyPlaced(num)
	}

	token, err := security.NewToken()
	if err != nil {
		return nil, err
	}
	lines := mergeItems(req.Items)
	var out *Created

	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		st, err := s.settings.GetForShare(ctx, tx)
		if err != nil {
			return err
		}
		if !st.StoreOpen {
			return httpx.Conflict(CodeStoreClosed, "The store is not taking orders right now.")
		}
		account, ok := st.Account(req.PaymentMethod)
		if !ok {
			return httpx.Validation(map[string]string{"payment_method": "not_available"})
		}

		products, err := loadProducts(ctx, tx, ids(lines), true)
		if err != nil {
			return err
		}
		var unavailable []map[string]int64
		var short []inventory.Shortage
		for _, l := range lines {
			p, ok := products[l.ProductID]
			switch {
			case !ok || !p.Sellable:
				unavailable = append(unavailable, map[string]int64{"product_id": l.ProductID})
			case p.Stock < l.Quantity:
				short = append(short, inventory.Shortage{ProductID: l.ProductID, Requested: l.Quantity, Available: p.Stock})
			}
		}
		if len(unavailable) > 0 {
			return httpx.Unprocessable(CodeProductUnavailable, "Some products are no longer available.").WithDetails(unavailable)
		}
		if len(short) > 0 {
			return (&inventory.InsufficientStockError{Shortages: short}).HTTPError()
		}

		now := time.Now()
		out = &Created{Status: StatusPendingPayment, PaymentMethod: req.PaymentMethod, PaymentAccount: account,
			TrackingToken: token, Items: make([]OrderItem, 0, len(lines))}
		for _, l := range lines {
			p := products[l.ProductID]
			item := OrderItem{ProductID: p.ID, Name: p.Name, Slug: p.Slug, UnitPricePaisa: p.unitPrice(), Quantity: l.Quantity}
			item.LineTotalPaisa = item.UnitPricePaisa * int64(l.Quantity)
			if p.ImageKey != nil {
				u := s.store.PublicURL(*p.ImageKey)
				item.ImageURL = &u
			}
			out.SubtotalPaisa += item.LineTotalPaisa
			out.Items = append(out.Items, item)
		}
		out.DeliveryChargePaisa = st.DeliveryCharge(req.District)
		out.TotalPaisa = out.SubtotalPaisa + out.DeliveryChargePaisa
		out.PaymentDueAt = now.Add(time.Duration(st.PaymentWindowHours) * time.Hour).UTC().Truncate(time.Second)

		orderID, err := s.insertOrder(ctx, tx, key, token, req, out, now)
		if err != nil {
			return err
		}
		for _, it := range out.Items {
			p := products[it.ProductID]
			if _, err := tx.Exec(ctx, `INSERT INTO order_items (order_id, product_id, product_name, product_slug, product_image_key,
				unit_price_paisa, regular_unit_price_paisa, quantity, line_total_paisa) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				orderID, it.ProductID, it.Name, it.Slug, p.ImageKey, it.UnitPricePaisa, p.RegularPaisa, it.Quantity, it.LineTotalPaisa); err != nil {
				return fmt.Errorf("insert order item: %w", err)
			}
		}
		if err := inventory.ReserveForOrder(ctx, tx, orderID, lines); err != nil {
			if e, ok := inventory.IsInsufficientStock(err); ok {
				return e.HTTPError()
			}
			return err
		}
		return InsertStatusEvent(ctx, tx, orderID, nil, StatusPendingPayment, ActorCustomer, 0, nil)
	})
	if err != nil {
		var he *httpx.Error
		if errors.As(err, &he) && he.Code == CodeOrderAlreadyPlaced && he.Extra == nil {
			// Lost the race with a concurrent request using the same key.
			if num, qerr := s.existingOrderNumber(ctx, key); qerr == nil && num != "" {
				return nil, alreadyPlaced(num)
			}
		}
		return nil, err
	}
	return out, nil
}

// insertOrder inserts the order row, retrying the random order number on a
// (rare) unique conflict. Each attempt runs in a savepoint.
func (s *Service) insertOrder(ctx context.Context, tx pgx.Tx, key uuid.UUID, token string, req CreateRequest, out *Created, now time.Time) (int64, error) {
	for attempt := 0; attempt < 8; attempt++ {
		num := NewOrderNumber(now)
		sp, err := tx.Begin(ctx)
		if err != nil {
			return 0, err
		}
		var id int64
		err = sp.QueryRow(ctx, `INSERT INTO orders (order_number, tracking_token_hash, idempotency_key, status, payment_method,
			customer_name, customer_phone, shipping_address, district, area, customer_note, subtotal_paisa, delivery_charge_paisa,
			total_paisa, payment_due_at, customer_ip)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) RETURNING id`,
			num, security.HashToken(token), key, StatusPendingPayment, req.PaymentMethod, req.CustomerName, req.CustomerPhone,
			req.ShippingAddress, req.District, req.Area, req.CustomerNote, out.SubtotalPaisa, out.DeliveryChargePaisa,
			out.TotalPaisa, out.PaymentDueAt, httpx.ClientIPPtr(ctx)).Scan(&id)
		if err == nil {
			if err := sp.Commit(ctx); err != nil {
				return 0, err
			}
			out.OrderNumber = num
			return id, nil
		}
		_ = sp.Rollback(ctx)
		switch {
		case database.IsUniqueViolation(err, "orders_order_number_key"):
			continue
		case database.IsUniqueViolation(err, "orders_idempotency_key_key"):
			return 0, httpx.Conflict(CodeOrderAlreadyPlaced, "This order was already placed.")
		default:
			return 0, fmt.Errorf("insert order: %w", err)
		}
	}
	return 0, errors.New("could not generate a unique order number")
}

// CreateHandler handles POST /orders.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	key, err := uuid.Parse(strings.TrimSpace(r.Header.Get("Idempotency-Key")))
	if err != nil || key == uuid.Nil {
		httpx.WriteError(w, r, &httpx.Error{Status: http.StatusBadRequest, Code: CodeIdempotencyRequired,
			Message: "An Idempotency-Key header (UUID) is required.", Fields: map[string]string{"Idempotency-Key": "invalid_uuid"}})
		return
	}
	var req CreateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out, err := h.svc.Create(r.Context(), key, req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.Created(w, out)
}
