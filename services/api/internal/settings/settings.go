// Package settings manages the single store_settings row.
package settings

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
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

// Payment methods.
const (
	MethodBkash = "BKASH"
	MethodNagad = "NAGAD"
)

// Settings is the full admin view of the store settings.
type Settings struct {
	BusinessName                    string    `json:"business_name"`
	LogoKey                         *string   `json:"-"`
	LogoURL                         *string   `json:"logo_url"`
	ContactPhone                    *string   `json:"contact_phone"`
	WhatsAppNumber                  *string   `json:"whatsapp_number"`
	Address                         *string   `json:"address"`
	DeliveryChargeInsideDhakaPaisa  int64     `json:"delivery_charge_inside_dhaka_paisa"`
	DeliveryChargeOutsideDhakaPaisa int64     `json:"delivery_charge_outside_dhaka_paisa"`
	BkashEnabled                    bool      `json:"bkash_enabled"`
	BkashNumber                     *string   `json:"bkash_number"`
	BkashAccountType                *string   `json:"bkash_account_type"`
	NagadEnabled                    bool      `json:"nagad_enabled"`
	NagadNumber                     *string   `json:"nagad_number"`
	NagadAccountType                *string   `json:"nagad_account_type"`
	PaymentInstructions             *string   `json:"payment_instructions"`
	PaymentWindowHours              int       `json:"payment_window_hours"`
	StoreOpen                       bool      `json:"store_open"`
	StoreClosedMessage              *string   `json:"store_closed_message"`
	UpdatedAt                       time.Time `json:"updated_at"`
}

// PaymentAccount is one enabled manual payment method.
type PaymentAccount struct {
	Method       string  `json:"method"`
	Number       string  `json:"number"`
	AccountType  string  `json:"account_type"`
	Instructions *string `json:"instructions"`
}

// DeliveryCharge returns the delivery charge for a district (PLAN §2).
func (s *Settings) DeliveryCharge(district string) int64 {
	if district == validate.InsideDhakaDistrict {
		return s.DeliveryChargeInsideDhakaPaisa
	}
	return s.DeliveryChargeOutsideDhakaPaisa
}

// Account returns the payment account for an enabled method.
func (s *Settings) Account(method string) (PaymentAccount, bool) {
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	switch {
	case method == MethodBkash && s.BkashEnabled && s.BkashNumber != nil:
		return PaymentAccount{Method: MethodBkash, Number: *s.BkashNumber, AccountType: deref(s.BkashAccountType), Instructions: s.PaymentInstructions}, true
	case method == MethodNagad && s.NagadEnabled && s.NagadNumber != nil:
		return PaymentAccount{Method: MethodNagad, Number: *s.NagadNumber, AccountType: deref(s.NagadAccountType), Instructions: s.PaymentInstructions}, true
	}
	return PaymentAccount{}, false
}

// EnabledAccounts returns the enabled payment methods in a fixed order.
func (s *Settings) EnabledAccounts() []PaymentAccount {
	out := []PaymentAccount{}
	for _, m := range []string{MethodBkash, MethodNagad} {
		if a, ok := s.Account(m); ok {
			out = append(out, a)
		}
	}
	return out
}

// PublicStore is the GET /store response (no internal fields).
type PublicStore struct {
	BusinessName                    string           `json:"business_name"`
	LogoURL                         *string          `json:"logo_url"`
	ContactPhone                    *string          `json:"contact_phone"`
	WhatsAppNumber                  *string          `json:"whatsapp_number"`
	Address                         *string          `json:"address"`
	DeliveryChargeInsideDhakaPaisa  int64            `json:"delivery_charge_inside_dhaka_paisa"`
	DeliveryChargeOutsideDhakaPaisa int64            `json:"delivery_charge_outside_dhaka_paisa"`
	PaymentMethods                  []PaymentAccount `json:"payment_methods"`
	PaymentWindowHours              int              `json:"payment_window_hours"`
	StoreOpen                       bool             `json:"store_open"`
	StoreClosedMessage              *string          `json:"store_closed_message"`
}

// UpdateRequest is the PUT /admin/settings body (full replace; logo has its own endpoint).
type UpdateRequest struct {
	BusinessName                    string  `json:"business_name" validate:"notblank,max=120"`
	ContactPhone                    *string `json:"contact_phone" validate:"omitempty,bdphone"`
	WhatsAppNumber                  *string `json:"whatsapp_number" validate:"omitempty,bdphone"`
	Address                         *string `json:"address" validate:"omitempty,max=500"`
	DeliveryChargeInsideDhakaPaisa  *int64  `json:"delivery_charge_inside_dhaka_paisa" validate:"required,min=0,max=10000000"`
	DeliveryChargeOutsideDhakaPaisa *int64  `json:"delivery_charge_outside_dhaka_paisa" validate:"required,min=0,max=10000000"`
	BkashEnabled                    bool    `json:"bkash_enabled"`
	BkashNumber                     *string `json:"bkash_number" validate:"omitempty,bdphone"`
	BkashAccountType                *string `json:"bkash_account_type" validate:"omitempty,oneof=PERSONAL MERCHANT AGENT"`
	NagadEnabled                    bool    `json:"nagad_enabled"`
	NagadNumber                     *string `json:"nagad_number" validate:"omitempty,bdphone"`
	NagadAccountType                *string `json:"nagad_account_type" validate:"omitempty,oneof=PERSONAL MERCHANT AGENT"`
	PaymentInstructions             *string `json:"payment_instructions" validate:"omitempty,max=1000"`
	PaymentWindowHours              int     `json:"payment_window_hours" validate:"min=1,max=168"`
	StoreOpen                       bool    `json:"store_open"`
	StoreClosedMessage              *string `json:"store_closed_message" validate:"omitempty,max=300"`
}

// blankToNil trims s and turns "" into nil.
func blankToNil(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func (req *UpdateRequest) normalize() map[string]string {
	req.BusinessName = strings.TrimSpace(req.BusinessName)
	for _, p := range []**string{&req.ContactPhone, &req.WhatsAppNumber, &req.Address, &req.BkashNumber,
		&req.BkashAccountType, &req.NagadNumber, &req.NagadAccountType, &req.PaymentInstructions, &req.StoreClosedMessage} {
		*p = blankToNil(*p)
	}
	fields := validate.Struct(req)
	if fields == nil {
		fields = map[string]string{}
	}
	phone := func(p *string) *string {
		if p == nil {
			return nil
		}
		if n, ok := validate.NormalizeBDPhone(*p); ok {
			return &n
		}
		return p
	}
	req.ContactPhone = phone(req.ContactPhone)
	req.BkashNumber = phone(req.BkashNumber)
	req.NagadNumber = phone(req.NagadNumber)
	if req.WhatsAppNumber != nil {
		if n, ok := validate.WhatsAppNumber(*req.WhatsAppNumber); ok {
			req.WhatsAppNumber = &n
		}
	}
	if req.BkashEnabled {
		if req.BkashNumber == nil {
			fields["bkash_number"] = "required"
		}
		if req.BkashAccountType == nil {
			fields["bkash_account_type"] = "required"
		}
	}
	if req.NagadEnabled {
		if req.NagadNumber == nil {
			fields["nagad_number"] = "required"
		}
		if req.NagadAccountType == nil {
			fields["nagad_account_type"] = "required"
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// Service reads and writes settings.
type Service struct {
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewService creates the settings service.
func NewService(pool *pgxpool.Pool, store storage.Storage) *Service {
	return &Service{pool: pool, store: store}
}

const selectSQL = `SELECT business_name, logo_key, contact_phone, whatsapp_number, address,
	delivery_charge_inside_dhaka_paisa, delivery_charge_outside_dhaka_paisa,
	bkash_enabled, bkash_number, bkash_account_type, nagad_enabled, nagad_number, nagad_account_type,
	payment_instructions, payment_window_hours, store_open, store_closed_message, updated_at
	FROM store_settings WHERE id = 1`

// Get loads the settings using db (pool or the caller's transaction).
func (s *Service) Get(ctx context.Context, db database.DBTX) (*Settings, error) {
	return s.load(ctx, db, selectSQL)
}

// GetForShare loads the settings with FOR SHARE (consistent within an order transaction).
func (s *Service) GetForShare(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	return s.load(ctx, tx, selectSQL+" FOR SHARE")
}

func (s *Service) load(ctx context.Context, db database.DBTX, sql string) (*Settings, error) {
	var st Settings
	err := db.QueryRow(ctx, sql).Scan(&st.BusinessName, &st.LogoKey, &st.ContactPhone, &st.WhatsAppNumber, &st.Address,
		&st.DeliveryChargeInsideDhakaPaisa, &st.DeliveryChargeOutsideDhakaPaisa,
		&st.BkashEnabled, &st.BkashNumber, &st.BkashAccountType, &st.NagadEnabled, &st.NagadNumber, &st.NagadAccountType,
		&st.PaymentInstructions, &st.PaymentWindowHours, &st.StoreOpen, &st.StoreClosedMessage, &st.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if st.LogoKey != nil {
		u := s.store.PublicURL(*st.LogoKey)
		st.LogoURL = &u
	}
	return &st, nil
}

// Public converts settings to the public /store view.
func (s *Settings) Public() PublicStore {
	return PublicStore{
		BusinessName: s.BusinessName, LogoURL: s.LogoURL, ContactPhone: s.ContactPhone, WhatsAppNumber: s.WhatsAppNumber,
		Address: s.Address, DeliveryChargeInsideDhakaPaisa: s.DeliveryChargeInsideDhakaPaisa,
		DeliveryChargeOutsideDhakaPaisa: s.DeliveryChargeOutsideDhakaPaisa, PaymentMethods: s.EnabledAccounts(),
		PaymentWindowHours: s.PaymentWindowHours, StoreOpen: s.StoreOpen, StoreClosedMessage: s.StoreClosedMessage,
	}
}

// Update replaces the editable settings.
func (s *Service) Update(ctx context.Context, req UpdateRequest) (*Settings, error) {
	if fields := req.normalize(); fields != nil {
		return nil, httpx.Validation(fields)
	}
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE store_settings SET business_name = $1, contact_phone = $2, whatsapp_number = $3, address = $4,
			delivery_charge_inside_dhaka_paisa = $5, delivery_charge_outside_dhaka_paisa = $6,
			bkash_enabled = $7, bkash_number = $8, bkash_account_type = $9, nagad_enabled = $10, nagad_number = $11,
			nagad_account_type = $12, payment_instructions = $13, payment_window_hours = $14, store_open = $15,
			store_closed_message = $16, updated_by = $17 WHERE id = 1`,
			req.BusinessName, req.ContactPhone, req.WhatsAppNumber, req.Address, *req.DeliveryChargeInsideDhakaPaisa,
			*req.DeliveryChargeOutsideDhakaPaisa, req.BkashEnabled, req.BkashNumber, req.BkashAccountType, req.NagadEnabled,
			req.NagadNumber, req.NagadAccountType, req.PaymentInstructions, req.PaymentWindowHours, req.StoreOpen,
			req.StoreClosedMessage, adminIDPtr(ctx))
		if err != nil {
			return fmt.Errorf("update settings: %w", err)
		}
		return audit.Write(ctx, tx, audit.ActionSettingsUpdate, audit.EntitySettings, 1, map[string]any{
			"store_open": req.StoreOpen, "bkash_enabled": req.BkashEnabled, "nagad_enabled": req.NagadEnabled,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, s.pool)
}

// SetLogo stores a new logo and removes the previous file after commit.
func (s *Service) SetLogo(ctx context.Context, img *storage.ValidatedImage) (*Settings, error) {
	key := storage.NewKey("logo", img.Ext, time.Now())
	if err := s.store.Put(ctx, storage.Public, key, bytes.NewReader(img.Data)); err != nil {
		return nil, httpx.Internal(err)
	}
	var old *string
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT logo_key FROM store_settings WHERE id = 1 FOR UPDATE`).Scan(&old); err != nil {
			return fmt.Errorf("lock settings: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE store_settings SET logo_key = $1, updated_by = $2 WHERE id = 1`, key, adminIDPtr(ctx)); err != nil {
			return fmt.Errorf("set logo: %w", err)
		}
		return audit.Write(ctx, tx, audit.ActionSettingsLogo, audit.EntitySettings, 1, map[string]any{"key": key})
	})
	if err != nil {
		_ = s.store.Delete(context.WithoutCancel(ctx), storage.Public, key)
		return nil, err
	}
	if old != nil {
		if err := s.store.Delete(ctx, storage.Public, *old); err != nil {
			slog.WarnContext(ctx, "delete old logo", "error", err.Error())
		}
	}
	return s.Get(ctx, s.pool)
}

func adminIDPtr(ctx context.Context) *int64 {
	if id := httpx.AdminID(ctx); id > 0 {
		return &id
	}
	return nil
}

// Handler exposes the settings endpoints.
type Handler struct{ svc *Service }

// NewHandler creates the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// PublicStore handles GET /store.
func (h *Handler) PublicStore(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Get(r.Context(), h.svc.pool)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	httpx.OK(w, st.Public())
}

// AdminGet handles GET /admin/settings.
func (h *Handler) AdminGet(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Get(r.Context(), h.svc.pool)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, st)
}

// AdminUpdate handles PUT /admin/settings.
func (h *Handler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	var req UpdateRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.svc.Update(r.Context(), req)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, st)
}

// AdminLogo handles POST /admin/settings/logo (multipart field "image").
func (h *Handler) AdminLogo(w http.ResponseWriter, r *http.Request) {
	img, err := storage.SingleImage(w, r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	st, err := h.svc.SetLogo(r.Context(), img)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, st)
}
