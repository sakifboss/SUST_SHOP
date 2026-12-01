// Package server wires the HTTP router: middleware, route groups and modules.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/auth"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/catalog"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/payment"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/middleware"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/report"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
)

// Deps are the dependencies the router needs.
type Deps struct {
	Config  *config.Config
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Storage *storage.Local
	// DisableRateLimits is for tests that fire many requests from one IP.
	DisableRateLimits bool
}

// RateLimit returns a per-client-IP limiter that answers with the API error shape.
func RateLimit(enabled bool, requests int, window time.Duration) func(http.Handler) http.Handler {
	if !enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	return httprate.LimitBy(requests, window,
		func(r *http.Request) (string, error) { return httpx.ClientIP(r.Context()).String(), nil },
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			httpx.WriteError(w, r, httpx.NewError(http.StatusTooManyRequests, httpx.CodeRateLimited, "Too many requests. Please wait and try again."))
		}),
	)
}

// New builds the API router.
func New(d Deps) http.Handler {
	cfg := d.Config
	limits := !d.DisableRateLimits

	authSvc := auth.NewService(d.Pool, cfg.CSRFSecret)
	authH := auth.NewHandler(authSvc, cfg.IsProduction(), cfg.AllowedOrigins())
	settingsSvc := settings.NewService(d.Pool, d.Storage)
	settingsH := settings.NewHandler(settingsSvc)
	catalogH := catalog.NewHandler(catalog.NewService(d.Pool, d.Storage))
	inventoryH := inventory.NewHandler(inventory.NewService(d.Pool, d.Storage))
	orderH := order.NewHandler(order.NewService(d.Pool, d.Storage, settingsSvc).WithSiteURL(cfg.PublicSiteURL))
	reportH := report.NewHandler(report.NewService(d.Pool))
	paymentH := payment.NewHandler(payment.NewService(d.Pool, d.Storage))

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP(cfg.TrustedProxyCIDRs))
	r.Use(middleware.Logger(d.Logger))
	r.Use(middleware.Recoverer(d.Logger))
	if !cfg.IsProduction() && len(cfg.CORSAllowedOrigins) > 0 {
		r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	}

	r.NotFound(func(w http.ResponseWriter, r *http.Request) { httpx.WriteError(w, r, httpx.NotFound()) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusMethodNotAllowed, httpx.CodeMethodNotAllowed, "Method not allowed."))
	})

	// Public uploads (product, category and logo images). Keys are random UUIDs, so they can be cached forever.
	if d.Storage != nil {
		r.Get("/uploads/*", uploadsHandler(d.Storage.PublicDir()))
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(middleware.SecurityHeaders(cfg.IsProduction()))
		r.Get("/health", healthHandler(d.Pool))

		// ---- public ----
		r.Get("/store", settingsH.PublicStore)
		r.Get("/categories", catalogH.PublicCategories)
		r.Get("/categories/{slug}", catalogH.PublicCategory)
		r.Get("/products", catalogH.PublicProducts)
		r.Get("/products/{slug}", catalogH.PublicProduct)
		r.With(RateLimit(limits, 60, time.Minute)).Post("/checkout/quote", orderH.Quote)
		r.With(RateLimit(limits, 10, time.Hour)).Post("/orders", orderH.Create)
		r.With(middleware.NoStore, RateLimit(limits, 5, 10*time.Minute)).Post("/orders/{token}/payment", paymentH.Submit)
		r.With(middleware.NoStore, RateLimit(limits, 60, time.Minute)).Get("/orders/track/{token}", orderH.Track)

		// ---- admin ----
		r.Route("/admin", func(r chi.Router) {
			r.Use(middleware.NoStore)
			r.With(RateLimit(limits, 5, time.Minute)).Post("/auth/login", authH.Login)

			r.Group(func(r chi.Router) {
				r.Use(authH.RequireAdmin)
				r.Use(authH.RequireCSRF)

				r.Get("/auth/me", authH.Me)
				r.Post("/auth/logout", authH.Logout)

				r.Get("/categories", catalogH.AdminListCategories)
				r.Post("/categories", catalogH.AdminCreateCategory)
				r.Put("/categories/{id}", catalogH.AdminUpdateCategory)
				r.Delete("/categories/{id}", catalogH.AdminDeleteCategory)
				r.Post("/categories/{id}/image", catalogH.AdminCategoryImage)

				r.Get("/products", catalogH.AdminListProducts)
				r.Post("/products", catalogH.AdminCreateProduct)
				r.Get("/products/{id}", catalogH.AdminGetProduct)
				r.Put("/products/{id}", catalogH.AdminUpdateProduct)
				r.Delete("/products/{id}", catalogH.AdminArchiveProduct)
				r.Post("/products/{id}/images", catalogH.AdminAddImages)
				r.Delete("/products/{id}/images/{imageId}", catalogH.AdminDeleteImage)
				r.Patch("/products/{id}/images/order", catalogH.AdminReorderImages)
				r.Post("/products/{id}/stock-adjustments", inventoryH.Adjust)
				r.Get("/products/{id}/stock-movements", inventoryH.Movements)
				r.Get("/inventory/low-stock", inventoryH.LowStock)

				r.Get("/orders", orderH.AdminList)
				r.Get("/orders/{id}", orderH.AdminGet)
				r.Patch("/orders/{id}/status", orderH.AdminChangeStatus)
				r.Post("/orders/{id}/tracking-link", orderH.AdminTrackingLink)

				r.Get("/payments", paymentH.AdminList)
				r.Get("/payments/{id}", paymentH.AdminGet)
				r.Get("/payments/{id}/screenshot", paymentH.AdminScreenshot)
				r.Post("/payments/{id}/verify", paymentH.AdminVerify)
				r.Post("/payments/{id}/reject", paymentH.AdminReject)

				r.Get("/dashboard/stats", reportH.Stats)
				r.Get("/reports/sales", reportH.Sales)
				r.Get("/reports/top-products", reportH.TopProducts)

				r.Get("/settings", settingsH.AdminGet)
				r.Put("/settings", settingsH.AdminUpdate)
				r.Post("/settings/logo", settingsH.AdminLogo)
			})
		})
	})
	return r
}

func healthHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		if err := pool.Ping(ctx); err != nil {
			slog.WarnContext(r.Context(), "health check: database ping failed", "error", err.Error())
			httpx.WriteError(w, r, httpx.NewError(http.StatusServiceUnavailable, httpx.CodeServiceUnavailable, "Database unavailable."))
			return
		}
		httpx.OK(w, map[string]string{"status": "ok"})
	}
}

// noDirFS hides directories so http.FileServer never renders a listing.
type noDirFS struct{ http.FileSystem }

func (fs noDirFS) Open(name string) (http.File, error) {
	f, err := fs.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

func uploadsHandler(dir string) http.HandlerFunc {
	fileServer := http.StripPrefix("/uploads", http.FileServer(noDirFS{http.Dir(dir)}))
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/uploads/")
		if !storage.ValidKey(key) {
			httpx.WriteError(w, r, httpx.NotFound())
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		fileServer.ServeHTTP(w, r)
	}
}
