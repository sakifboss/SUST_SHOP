// Command api runs the BD Shop HTTP API.
//
//	api              start the server
//	api -migrate     apply pending migrations, then start the server
//	api -healthcheck call /api/v1/health on the local server and exit 0/1 (for Docker)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // Asia/Dhaka must work in a scratch image.

	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/order"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/server"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
)

func main() {
	migrate := flag.Bool("migrate", false, "apply pending migrations before starting")
	healthcheck := flag.Bool("healthcheck", false, "check the local server's health endpoint and exit")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck())
	}
	if err := run(*migrate); err != nil {
		slog.Error("api stopped with error", "error", err.Error())
		os.Exit(1)
	}
}

func run(migrate bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	level := slog.LevelInfo
	if !cfg.IsProduction() {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	if migrate {
		m, err := database.NewMigrator(pool)
		if err != nil {
			return err
		}
		n, err := m.Up(ctx)
		_ = m.Close()
		if err != nil {
			return err
		}
		logger.Info("migrations applied", "count", n)
	}

	store, err := storage.NewLocal(cfg.StorageDir)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.APIPort),
		Handler:           server.New(server.Deps{Config: cfg, Pool: pool, Logger: logger, Storage: store}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	// Unpaid-order expiry job (PLAN §6.6); stops when ctx is cancelled on shutdown.
	jobDone := make(chan struct{})
	go func() {
		defer close(jobDone)
		orders := order.NewService(pool, store, settings.NewService(pool, store))
		orders.RunExpiryJob(ctx, cfg.ExpiryJobInterval, logger)
	}()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	select {
	case <-jobDone:
	case <-shutdownCtx.Done():
	}
	logger.Info("shutdown complete")
	return nil
}

func runHealthcheck() int {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/v1/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: status", resp.StatusCode)
		return 1
	}
	return 0
}
