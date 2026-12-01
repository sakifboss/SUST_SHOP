// Package report computes the admin dashboard numbers and sales reports.
// Definitions are in PLAN §2; days are Asia/Dhaka days.
package report

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/catalog"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
)

// PendingStatuses are the "pending orders" statuses (PLAN §2).
var PendingStatuses = []string{
	order.StatusPendingPayment, order.StatusPaymentSubmitted, order.StatusPaymentVerified, order.StatusConfirmed, order.StatusProcessing,
}

// Stats is GET /admin/dashboard/stats.
type Stats struct {
	TotalOrders                 int64 `json:"total_orders"`
	TotalSalesPaisa             int64 `json:"total_sales_paisa"`
	RevenuePaisa                int64 `json:"revenue_paisa"`
	PendingOrders               int64 `json:"pending_orders"`
	PendingPaymentVerifications int64 `json:"pending_payment_verifications"`
	CompletedOrders             int64 `json:"completed_orders"`
	TotalProducts               int64 `json:"total_products"`
	LowStockProducts            int64 `json:"low_stock_products"`
}

// Service implements reports.
type Service struct{ pool *pgxpool.Pool }

// NewService creates the report service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Stats computes the dashboard numbers.
//   - total sales = sum(total_paisa), revenue = sum(subtotal_paisa) over sales statuses
//   - pending = PENDING_PAYMENT…PROCESSING, completed = DELIVERED
func (s *Service) Stats(ctx context.Context) (*Stats, error) {
	var st Stats
	err := s.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM orders),
		(SELECT COALESCE(sum(total_paisa), 0) FROM orders WHERE status = ANY($1)),
		(SELECT COALESCE(sum(subtotal_paisa), 0) FROM orders WHERE status = ANY($1)),
		(SELECT count(*) FROM orders WHERE status = ANY($2)),
		(SELECT count(*) FROM payments WHERE status = 'PENDING_VERIFICATION'),
		(SELECT count(*) FROM orders WHERE status = 'DELIVERED'),
		(SELECT count(*) FROM products WHERE deleted_at IS NULL),
		(SELECT count(*) FROM products WHERE deleted_at IS NULL AND stock_quantity <= low_stock_threshold)`,
		catalog.SalesStatuses, PendingStatuses).
		Scan(&st.TotalOrders, &st.TotalSalesPaisa, &st.RevenuePaisa, &st.PendingOrders, &st.PendingPaymentVerifications,
			&st.CompletedOrders, &st.TotalProducts, &st.LowStockProducts)
	if err != nil {
		return nil, fmt.Errorf("dashboard stats: %w", err)
	}
	return &st, nil
}

// SalesBucket is one period of the sales report.
type SalesBucket struct {
	PeriodStart  string `json:"period_start"` // YYYY-MM-DD (Dhaka)
	Orders       int64  `json:"orders"`
	SalesPaisa   int64  `json:"sales_paisa"`
	RevenuePaisa int64  `json:"revenue_paisa"`
}

// SalesReport is GET /admin/reports/sales.
type SalesReport struct {
	Period            string        `json:"period"`
	From              string        `json:"from"`
	To                string        `json:"to"`
	Buckets           []SalesBucket `json:"buckets"`
	TotalOrders       int64         `json:"total_orders"`
	TotalSalesPaisa   int64         `json:"total_sales_paisa"`
	TotalRevenuePaisa int64         `json:"total_revenue_paisa"`
}

// Periods map to Postgres date_trunc units (whitelisted).
var periods = map[string]string{"day": "day", "week": "week", "month": "month"}

// maxBuckets bounds the zero-filled series.
const maxBuckets = 400

// Sales groups sales-status orders by Dhaka day/week/month between from and to
// (inclusive Dhaka dates). Every bucket in range is present (zero-filled).
func (s *Service) Sales(ctx context.Context, period string, from, to time.Time) (*SalesReport, error) {
	unit, ok := periods[period]
	if !ok {
		return nil, httpx.Validation(map[string]string{"period": "invalid_choice"})
	}
	if to.Before(from) {
		return nil, httpx.Validation(map[string]string{"to": "before_from"})
	}
	days := int(to.Sub(from).Hours()/24) + 1
	if (unit == "day" && days > maxBuckets) || days > 3*366 {
		return nil, httpx.Validation(map[string]string{"from": "range_too_large"})
	}
	rows, err := s.pool.Query(ctx, `
		WITH series AS (
			SELECT generate_series(date_trunc($1, $2::date::timestamp), date_trunc($1, $3::date::timestamp), ('1 ' || $1)::interval) AS bucket
		), sales AS (
			SELECT date_trunc($1, created_at AT TIME ZONE 'Asia/Dhaka') AS bucket,
				count(*) AS orders, sum(total_paisa) AS sales, sum(subtotal_paisa) AS revenue
			FROM orders
			WHERE status = ANY($4)
			  AND created_at >= ($2::date::timestamp AT TIME ZONE 'Asia/Dhaka')
			  AND created_at < (($3::date + 1)::timestamp AT TIME ZONE 'Asia/Dhaka')
			GROUP BY 1
		)
		SELECT to_char(series.bucket, 'YYYY-MM-DD'), COALESCE(sales.orders, 0), COALESCE(sales.sales, 0), COALESCE(sales.revenue, 0)
		FROM series LEFT JOIN sales ON sales.bucket = series.bucket
		ORDER BY series.bucket`,
		unit, from.Format("2006-01-02"), to.Format("2006-01-02"), catalog.SalesStatuses)
	if err != nil {
		return nil, fmt.Errorf("sales report: %w", err)
	}
	buckets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SalesBucket, error) {
		var b SalesBucket
		return b, row.Scan(&b.PeriodStart, &b.Orders, &b.SalesPaisa, &b.RevenuePaisa)
	})
	if err != nil {
		return nil, err
	}
	r := &SalesReport{Period: period, From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Buckets: buckets}
	for _, b := range buckets {
		r.TotalOrders += b.Orders
		r.TotalSalesPaisa += b.SalesPaisa
		r.TotalRevenuePaisa += b.RevenuePaisa
	}
	return r, nil
}

// TopProduct is one row of GET /admin/reports/top-products.
type TopProduct struct {
	ProductID    int64  `json:"product_id"`
	Name         string `json:"name"`
	QuantitySold int64  `json:"quantity_sold"`
	SalesPaisa   int64  `json:"sales_paisa"`
	Orders       int64  `json:"orders"`
}

// TopProducts ranks products by quantity sold in sales-status orders.
func (s *Service) TopProducts(ctx context.Context, from, to time.Time, limit int) ([]TopProduct, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.product_id, COALESCE(p.name, max(i.product_name)), sum(i.quantity), sum(i.line_total_paisa), count(DISTINCT o.id)
		FROM order_items i JOIN orders o ON o.id = i.order_id LEFT JOIN products p ON p.id = i.product_id
		WHERE o.status = ANY($1)
		  AND o.created_at >= ($2::date::timestamp AT TIME ZONE 'Asia/Dhaka')
		  AND o.created_at < (($3::date + 1)::timestamp AT TIME ZONE 'Asia/Dhaka')
		GROUP BY i.product_id, p.name
		ORDER BY sum(i.quantity) DESC, sum(i.line_total_paisa) DESC, i.product_id
		LIMIT $4`, catalog.SalesStatuses, from.Format("2006-01-02"), to.Format("2006-01-02"), limit)
	if err != nil {
		return nil, fmt.Errorf("top products: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TopProduct, error) {
		var t TopProduct
		return t, row.Scan(&t.ProductID, &t.Name, &t.QuantitySold, &t.SalesPaisa, &t.Orders)
	})
}

// ---- handlers ----

// Handler exposes the report endpoints.
type Handler struct {
	svc *Service
	now func() time.Time
}

// NewHandler creates the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc, now: time.Now} }

// dateRange parses from/to (YYYY-MM-DD, Dhaka). Missing values default to the last `days` days.
func (h *Handler) dateRange(r *http.Request, days int) (time.Time, time.Time, error) {
	today := h.now().In(order.Dhaka())
	to := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, order.Dhaka())
	from := to.AddDate(0, 0, -(days - 1))
	fields := map[string]string{}
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := order.ParseDhakaDate(v)
		if err != nil {
			fields["from"] = "invalid_date"
		}
		from = t
	}
	if v := r.URL.Query().Get("to"); v != "" {
		t, err := order.ParseDhakaDate(v)
		if err != nil {
			fields["to"] = "invalid_date"
		}
		to = t
	}
	if len(fields) > 0 {
		return from, to, httpx.Validation(fields)
	}
	return from, to, nil
}

// Stats handles GET /admin/dashboard/stats.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Stats(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, st)
}

// Sales handles GET /admin/reports/sales?period=day|week|month&from&to.
func (h *Handler) Sales(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "day"
	}
	defaultDays := map[string]int{"day": 30, "week": 12 * 7, "month": 365}[period]
	if defaultDays == 0 {
		defaultDays = 30
	}
	from, to, err := h.dateRange(r, defaultDays)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	rep, err := h.svc.Sales(r.Context(), period, from, to)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, rep)
}

// TopProducts handles GET /admin/reports/top-products?from&to&limit.
func (h *Handler) TopProducts(w http.ResponseWriter, r *http.Request) {
	from, to, err := h.dateRange(r, 30)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	limit := 10
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			httpx.WriteError(w, r, httpx.Validation(map[string]string{"limit": "invalid_limit"}))
			return
		}
		limit = n
	}
	list, err := h.svc.TopProducts(r.Context(), from, to, limit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if list == nil {
		list = []TopProduct{}
	}
	httpx.OK(w, list)
}
