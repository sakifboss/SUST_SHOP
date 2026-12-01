package order

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/inventory"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
)

const (
	expiryBatchSize = 50
	expiryNote      = "Payment was not received before the deadline."
)

// ExpireUnpaid cancels PENDING_PAYMENT orders whose payment deadline has passed
// and releases their stock (PLAN §6.6). PAYMENT_SUBMITTED orders are never touched.
// Rows are taken with FOR UPDATE SKIP LOCKED so several API instances can run it safely.
func (s *Service) ExpireUnpaid(ctx context.Context) (int, error) {
	total := 0
	for {
		n, err := s.expireBatch(ctx)
		total += n
		if err != nil {
			return total, err
		}
		if n < expiryBatchSize || ctx.Err() != nil {
			return total, ctx.Err()
		}
	}
}

func (s *Service) expireBatch(ctx context.Context) (int, error) {
	count := 0
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM orders
			WHERE status = $1 AND payment_due_at < now()
			ORDER BY payment_due_at, id
			FOR UPDATE SKIP LOCKED LIMIT $2`, StatusPendingPayment, expiryBatchSize)
		if err != nil {
			return fmt.Errorf("select expired orders: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		note := expiryNote
		for _, id := range ids {
			if err := Transition(ctx, tx, id, StatusPendingPayment, StatusCancelled, ActorSystem, 0, &note); err != nil {
				return fmt.Errorf("expire order %d: %w", id, err)
			}
			if _, err := inventory.ReleaseForOrder(ctx, tx, id); err != nil {
				return fmt.Errorf("release stock for order %d: %w", id, err)
			}
		}
		count = len(ids)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

// RunExpiryJob runs ExpireUnpaid now and then every interval until ctx is cancelled.
func (s *Service) RunExpiryJob(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	run := func() {
		n, err := s.ExpireUnpaid(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			logger.Error("expiry job failed", "error", err.Error(), "cancelled", n)
		case n > 0:
			logger.Info("expiry job cancelled unpaid orders", "count", n)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logger.Info("expiry job stopped")
			return
		case <-ticker.C:
			run()
		}
	}
}
