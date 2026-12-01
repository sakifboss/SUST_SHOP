// Package server wires the HTTP router: middleware, route groups and modules.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/middleware"
)

// Deps are the dependencies the router needs.
type Deps struct {
	Config *config.Config
	Pool   *pgxpool.Pool
	Logger *slog.Logger
}

// New builds the API router.
func New(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP(d.Config.TrustedProxyCIDRs))
	r.Use(middleware.Logger(d.Logger))
	r.Use(middleware.Recoverer(d.Logger))
	r.Use(middleware.SecurityHeaders(d.Config.IsProduction()))
	if !d.Config.IsProduction() && len(d.Config.CORSAllowedOrigins) > 0 {
		r.Use(middleware.CORS(d.Config.CORSAllowedOrigins))
	}

	r.NotFound(func(w http.ResponseWriter, r *http.Request) { httpx.WriteError(w, r, httpx.NotFound()) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NewError(http.StatusMethodNotAllowed, httpx.CodeMethodNotAllowed, "Method not allowed."))
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", healthHandler(d.Pool))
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
