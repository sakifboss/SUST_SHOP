-- +goose Up
-- "Latest payment of an order" (admin order list, order detail, tracking page)
-- filters payments by order_id over all statuses. The only order_id index is the
-- partial payments_one_live_per_order, so without this index every lookup was a
-- sequential scan of payments (measured with EXPLAIN on 10k orders, phase 7).
CREATE INDEX payments_order_created_idx ON payments (order_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX IF EXISTS payments_order_created_idx;
