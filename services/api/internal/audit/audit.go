// Package audit writes the append-only admin audit log.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
)

// Actions (PLAN §9).
const (
	ActionLogin                  = "auth.login"
	ActionLoginFailed            = "auth.login_failed"
	ActionLogout                 = "auth.logout"
	ActionPaymentVerify          = "payment.verify"
	ActionPaymentReject          = "payment.reject"
	ActionOrderStatusChange      = "order.status_change"
	ActionOrderTrackingLinkRegen = "order.tracking_link_regenerated"
	ActionProductCreate          = "product.create"
	ActionProductUpdate          = "product.update"
	ActionProductArchive         = "product.archive"
	ActionProductImageAdd        = "product.image_add"
	ActionProductImageDelete     = "product.image_delete"
	ActionProductImageReorder    = "product.image_reorder"
	ActionCategoryCreate         = "category.create"
	ActionCategoryUpdate         = "category.update"
	ActionCategoryDelete         = "category.delete"
	ActionCategoryImage          = "category.image"
	ActionStockAdjust            = "stock.adjust"
	ActionSettingsUpdate         = "settings.update"
	ActionSettingsLogo           = "settings.logo"
)

// Entity types.
const (
	EntityAdminUser = "admin_user"
	EntityProduct   = "product"
	EntityCategory  = "category"
	EntityOrder     = "order"
	EntityPayment   = "payment"
	EntitySettings  = "store_settings"
)

// Write appends one audit row. The admin id, client IP and User-Agent come from
// ctx (set by middleware). Pass db = the caller's transaction so the audit row
// commits or rolls back together with the change it describes.
func Write(ctx context.Context, db database.DBTX, action, entityType string, entityID int64, metadata map[string]any) error {
	return WriteAs(ctx, db, httpx.AdminID(ctx), action, entityType, entityID, metadata)
}

// WriteAs is Write with an explicit admin id (0 = none), used by login where
// the admin is not yet in the context.
func WriteAs(ctx context.Context, db database.DBTX, adminID int64, action, entityType string, entityID int64, metadata map[string]any) error {
	if metadata == nil {
		metadata = map[string]any{}
	}
	meta, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("audit: marshal metadata: %w", err)
	}
	var admin, entity *int64
	if adminID > 0 {
		admin = &adminID
	}
	if entityID > 0 {
		entity = &entityID
	}
	var ua *string
	if s := httpx.UserAgent(ctx); s != "" {
		ua = &s
	}
	_, err = db.Exec(ctx, `
		INSERT INTO audit_logs (admin_user_id, action, entity_type, entity_id, metadata, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		admin, action, entityType, entity, meta, httpx.ClientIPPtr(ctx), ua)
	if err != nil {
		return fmt.Errorf("audit: insert %s: %w", action, err)
	}
	return nil
}
