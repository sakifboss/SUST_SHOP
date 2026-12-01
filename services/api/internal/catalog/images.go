package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/audit"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
)

func lockLiveProduct(ctx context.Context, tx pgx.Tx, id int64) error {
	var x int64
	err := tx.QueryRow(ctx, `SELECT id FROM products WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&x)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound()
	}
	return err
}

// AddImages stores validated images and appends them to the gallery.
func (s *Service) AddImages(ctx context.Context, productID int64, imgs []*storage.ValidatedImage, alt *string) ([]AdminImage, error) {
	keys := make([]string, 0, len(imgs))
	cleanup := func() {
		for _, k := range keys {
			_ = s.store.Delete(context.WithoutCancel(ctx), storage.Public, k)
		}
	}
	for _, img := range imgs {
		key := storage.NewKey("products", img.Ext, time.Now())
		if err := s.store.Put(ctx, storage.Public, key, bytes.NewReader(img.Data)); err != nil {
			cleanup()
			return nil, httpx.Internal(err)
		}
		keys = append(keys, key)
	}
	var out []AdminImage
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockLiveProduct(ctx, tx, productID); err != nil {
			return err
		}
		var count, next int
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(max(sort_order) + 1, 0) FROM product_images WHERE product_id = $1`, productID).
			Scan(&count, &next); err != nil {
			return err
		}
		if count+len(keys) > MaxImagesPerProduct {
			return httpx.Unprocessable(CodeTooManyImages, fmt.Sprintf("A product can have at most %d images.", MaxImagesPerProduct))
		}
		for i, k := range keys {
			if _, err := tx.Exec(ctx, `INSERT INTO product_images (product_id, storage_key, alt_text, sort_order) VALUES ($1, $2, $3, $4)`,
				productID, k, alt, next+i); err != nil {
				return fmt.Errorf("insert image: %w", err)
			}
		}
		if err := audit.Write(ctx, tx, audit.ActionProductImageAdd, audit.EntityProduct, productID, map[string]any{"keys": keys}); err != nil {
			return err
		}
		var err error
		out, err = s.adminImages(ctx, tx, productID)
		return err
	})
	if err != nil {
		cleanup()
		return nil, err
	}
	return out, nil
}

// DeleteImage removes one image and renumbers the rest. The file is kept if an
// order item snapshot still references it.
func (s *Service) DeleteImage(ctx context.Context, productID, imageID int64) ([]AdminImage, error) {
	var key string
	var referenced bool
	var out []AdminImage
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockLiveProduct(ctx, tx, productID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `DELETE FROM product_images WHERE id = $1 AND product_id = $2 RETURNING storage_key`, imageID, productID).Scan(&key)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE product_images i SET sort_order = r.rn - 1
			FROM (SELECT id, row_number() OVER (ORDER BY sort_order, id) AS rn FROM product_images WHERE product_id = $1) r
			WHERE i.id = r.id`, productID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_items WHERE product_image_key = $1)`, key).Scan(&referenced); err != nil {
			return err
		}
		if err := audit.Write(ctx, tx, audit.ActionProductImageDelete, audit.EntityProduct, productID, map[string]any{"image_id": imageID, "key": key}); err != nil {
			return err
		}
		out, err = s.adminImages(ctx, tx, productID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !referenced {
		if err := s.store.Delete(ctx, storage.Public, key); err != nil {
			slog.WarnContext(ctx, "delete product image file", "error", err.Error())
		}
	}
	return out, nil
}

// ReorderRequest lists every image id of the product in the new order.
type ReorderRequest struct {
	ImageIDs []int64 `json:"image_ids" validate:"required,min=1,max=10,dive,min=1"`
}

// ReorderImages sets sort_order from the given order. The list must contain
// exactly the product's image ids. The first image becomes the primary image.
func (s *Service) ReorderImages(ctx context.Context, productID int64, ids []int64) ([]AdminImage, error) {
	var out []AdminImage
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockLiveProduct(ctx, tx, productID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM product_images WHERE product_id = $1`, productID)
		if err != nil {
			return err
		}
		current, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		have := map[int64]bool{}
		for _, id := range current {
			have[id] = true
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if !have[id] || seen[id] {
				return httpx.Validation(map[string]string{"image_ids": "must_match_product_images"})
			}
			seen[id] = true
		}
		if len(ids) != len(current) {
			return httpx.Validation(map[string]string{"image_ids": "must_match_product_images"})
		}
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE product_images SET sort_order = $2 WHERE id = $1`, id, i); err != nil {
				return err
			}
		}
		if err := audit.Write(ctx, tx, audit.ActionProductImageReorder, audit.EntityProduct, productID, map[string]any{"image_ids": ids}); err != nil {
			return err
		}
		out, err = s.adminImages(ctx, tx, productID)
		return err
	})
	return out, err
}

// AdminAddImages handles POST /admin/products/{id}/images (multipart field "images",
// one or more files; optional "alt_text").
func (h *Handler) AdminAddImages(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := httpx.ParseMultipart(w, r); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	files := httpx.FormFiles(r, "images")
	if len(files) == 0 {
		httpx.WriteError(w, r, httpx.Validation(map[string]string{"images": "required"}))
		return
	}
	if len(files) > MaxImagesPerProduct {
		httpx.WriteError(w, r, httpx.Validation(map[string]string{"images": "too_many"}))
		return
	}
	imgs := make([]*storage.ValidatedImage, 0, len(files))
	for _, fh := range files {
		img, err := storage.ValidateUpload(fh)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		imgs = append(imgs, img)
	}
	var alt *string
	if a := strings.TrimSpace(httpx.FormValue(r, "alt_text")); a != "" {
		if utf8.RuneCountInString(a) > 200 {
			httpx.WriteError(w, r, httpx.Validation(map[string]string{"alt_text": "too_long"}))
			return
		}
		alt = &a
	}
	out, err := h.svc.AddImages(r.Context(), id, imgs, alt)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.Created(w, out)
}

// AdminDeleteImage handles DELETE /admin/products/{id}/images/{imageId}.
func (h *Handler) AdminDeleteImage(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	imageID, err := httpx.PathID(r, "imageId")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out, err := h.svc.DeleteImage(r.Context(), id, imageID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, out)
}

// AdminReorderImages handles PATCH /admin/products/{id}/images/order.
func (h *Handler) AdminReorderImages(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var req ReorderRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if fields := validateStruct(req); fields != nil {
		httpx.WriteError(w, r, httpx.Validation(fields))
		return
	}
	out, err := h.svc.ReorderImages(r.Context(), id, req.ImageIDs)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.OK(w, out)
}
