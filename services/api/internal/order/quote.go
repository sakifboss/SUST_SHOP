package order

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/validate"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
)

// QuoteRequest is the POST /checkout/quote body.
type QuoteRequest struct {
	Items    []ItemRequest `json:"items" validate:"required,min=1,max=50,dive"`
	District *string       `json:"district" validate:"omitempty,district"`
}

// QuoteItem is one priced line. Problem is null when the line can be ordered as is.
type QuoteItem struct {
	ProductID             int64   `json:"product_id"`
	Slug                  *string `json:"slug"`
	Name                  *string `json:"name"`
	ImageURL              *string `json:"image_url"`
	UnitPricePaisa        *int64  `json:"unit_price_paisa"`
	RegularUnitPricePaisa *int64  `json:"regular_unit_price_paisa"`
	Quantity              int     `json:"quantity"`
	LineTotalPaisa        int64   `json:"line_total_paisa"`
	Problem               *string `json:"problem"`
	// Only set for INSUFFICIENT_STOCK, so the customer can lower the quantity.
	AvailableQuantity *int `json:"available_quantity,omitempty"`
}

// Quote is the POST /checkout/quote response. Nothing is saved.
type Quote struct {
	Items               []QuoteItem `json:"items"`
	SubtotalPaisa       int64       `json:"subtotal_paisa"`
	District            *string     `json:"district"`
	DeliveryChargePaisa *int64      `json:"delivery_charge_paisa"`
	TotalPaisa          *int64      `json:"total_paisa"`
	HasProblems         bool        `json:"has_problems"`
	StoreOpen           bool        `json:"store_open"`
}

// Service implements the order module.
type Service struct {
	pool     *pgxpool.Pool
	store    storage.Storage
	settings *settings.Service
	siteURL  string
}

// NewService creates the order service.
func NewService(pool *pgxpool.Pool, store storage.Storage, st *settings.Service) *Service {
	return &Service{pool: pool, store: store, settings: st}
}

func validateItems(items []ItemRequest, fields map[string]string) {
	merged := map[int64]int{}
	for _, it := range items {
		merged[it.ProductID] += it.Quantity
	}
	for i, it := range items {
		if merged[it.ProductID] > MaxQuantity {
			fields[fmt.Sprintf("items[%d].quantity", i)] = "too_large"
		}
	}
}

// Quote prices a cart from current database values.
func (s *Service) Quote(ctx context.Context, req QuoteRequest) (*Quote, error) {
	if req.District != nil {
		d := strings.TrimSpace(*req.District)
		req.District = &d
		if d == "" {
			req.District = nil
		}
	}
	fields := validate.Struct(req)
	if fields == nil {
		fields = map[string]string{}
	}
	validateItems(req.Items, fields)
	if len(fields) > 0 {
		return nil, httpx.Validation(fields)
	}

	st, err := s.settings.Get(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	lines := mergeItems(req.Items)
	products, err := loadProducts(ctx, s.pool, ids(lines), false)
	if err != nil {
		return nil, err
	}

	q := &Quote{Items: make([]QuoteItem, 0, len(lines)), District: req.District, StoreOpen: st.StoreOpen}
	for _, l := range lines {
		item := QuoteItem{ProductID: l.ProductID, Quantity: l.Quantity}
		p, ok := products[l.ProductID]
		if ok {
			price, regular := p.unitPrice(), p.RegularPaisa
			item.Slug, item.Name, item.UnitPricePaisa, item.RegularUnitPricePaisa = &p.Slug, &p.Name, &price, &regular
			if p.ImageKey != nil {
				u := s.store.PublicURL(*p.ImageKey)
				item.ImageURL = &u
			}
		}
		problem := ""
		switch {
		case !ok || !p.Sellable:
			problem = ProblemUnavailable
		case p.Stock <= 0:
			problem = ProblemOutOfStock
		case p.Stock < l.Quantity:
			problem = ProblemInsufficientStock
			avail := p.Stock
			item.AvailableQuantity = &avail
		}
		if problem != "" {
			item.Problem = &problem
			q.HasProblems = true
		} else {
			item.LineTotalPaisa = *item.UnitPricePaisa * int64(l.Quantity)
			q.SubtotalPaisa += item.LineTotalPaisa
		}
		q.Items = append(q.Items, item)
	}
	if req.District != nil {
		charge := st.DeliveryCharge(*req.District)
		total := q.SubtotalPaisa + charge
		q.DeliveryChargePaisa, q.TotalPaisa = &charge, &total
	}
	return q, nil
}

// Handler exposes the order endpoints.
type Handler struct{ svc *Service }

// NewHandler creates the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Quote handles POST /checkout/quote.
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
	var req QuoteRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	q, err := h.svc.Quote(r.Context(), req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.OK(w, q)
}
