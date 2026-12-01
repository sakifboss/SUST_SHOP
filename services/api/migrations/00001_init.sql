-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- ---------------------------------------------------------------
-- Admin users and sessions
-- ---------------------------------------------------------------
CREATE TABLE admin_users (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email                 TEXT        NOT NULL UNIQUE CHECK (email = lower(email)),
    username              TEXT        NOT NULL UNIQUE CHECK (username = lower(username)),
    full_name             TEXT        NOT NULL,
    password_hash         TEXT        NOT NULL,             -- Argon2id PHC string
    role                  TEXT        NOT NULL DEFAULT 'OWNER' CHECK (role IN ('OWNER', 'STAFF')),
    is_active             BOOLEAN     NOT NULL DEFAULT TRUE,
    failed_login_attempts INT         NOT NULL DEFAULT 0 CHECK (failed_login_attempts >= 0),
    locked_until          TIMESTAMPTZ,
    last_login_at         TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admin_sessions (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    admin_user_id BIGINT      NOT NULL REFERENCES admin_users (id) ON DELETE CASCADE,
    token_hash    BYTEA       NOT NULL UNIQUE,              -- SHA-256 of the cookie token
    ip_address    INET,
    user_agent    TEXT,
    expires_at    TIMESTAMPTZ NOT NULL,
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX admin_sessions_admin_user_id_idx ON admin_sessions (admin_user_id);
CREATE INDEX admin_sessions_expires_at_idx    ON admin_sessions (expires_at);

-- ---------------------------------------------------------------
-- Catalog
-- ---------------------------------------------------------------
CREATE TABLE categories (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id   BIGINT REFERENCES categories (id) ON DELETE RESTRICT,
    name        TEXT        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    slug        TEXT        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    description TEXT,
    image_key   TEXT,
    sort_order  INT         NOT NULL DEFAULT 0,
    is_active   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ,
    CONSTRAINT categories_not_own_parent CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE UNIQUE INDEX categories_slug_key      ON categories (slug) WHERE deleted_at IS NULL;
CREATE INDEX        categories_parent_id_idx ON categories (parent_id) WHERE deleted_at IS NULL;

CREATE TABLE products (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    category_id         BIGINT      NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    name                TEXT        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    slug                TEXT        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    sku                 TEXT,
    short_description   TEXT,
    description         TEXT,
    regular_price_paisa BIGINT      NOT NULL CHECK (regular_price_paisa > 0),
    sale_price_paisa    BIGINT      CHECK (sale_price_paisa > 0),
    stock_quantity      INT         NOT NULL DEFAULT 0 CHECK (stock_quantity >= 0),
    low_stock_threshold INT         NOT NULL DEFAULT 5 CHECK (low_stock_threshold >= 0),
    is_active           BOOLEAN     NOT NULL DEFAULT TRUE,
    is_featured         BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,
    CONSTRAINT products_sale_below_regular
        CHECK (sale_price_paisa IS NULL OR sale_price_paisa < regular_price_paisa)
);
CREATE UNIQUE INDEX products_slug_key            ON products (slug) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX products_sku_key             ON products (sku)  WHERE sku IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX        products_category_id_idx     ON products (category_id) WHERE deleted_at IS NULL;
CREATE INDEX        products_active_created_idx  ON products (created_at DESC) WHERE is_active AND deleted_at IS NULL;
CREATE INDEX        products_effective_price_idx ON products ((COALESCE(sale_price_paisa, regular_price_paisa)))
                                                 WHERE is_active AND deleted_at IS NULL;
CREATE INDEX        products_name_trgm_idx       ON products USING gin (name gin_trgm_ops);

CREATE TABLE product_images (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id  BIGINT      NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    storage_key TEXT        NOT NULL UNIQUE,                -- e.g. products/2026/12/<uuid>.webp
    alt_text    TEXT,
    sort_order  INT         NOT NULL DEFAULT 0,             -- 0 = primary image
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX product_images_product_id_idx ON product_images (product_id, sort_order);

-- ---------------------------------------------------------------
-- Store settings (exactly one row)
-- ---------------------------------------------------------------
CREATE TABLE store_settings (
    id                                  SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    business_name                       TEXT        NOT NULL,
    logo_key                            TEXT,
    contact_phone                       TEXT,
    whatsapp_number                     TEXT CHECK (whatsapp_number ~ '^8801[3-9][0-9]{8}$'),
    address                             TEXT,
    delivery_charge_inside_dhaka_paisa  BIGINT      NOT NULL DEFAULT 6000  CHECK (delivery_charge_inside_dhaka_paisa >= 0),
    delivery_charge_outside_dhaka_paisa BIGINT      NOT NULL DEFAULT 12000 CHECK (delivery_charge_outside_dhaka_paisa >= 0),
    bkash_enabled                       BOOLEAN     NOT NULL DEFAULT FALSE,
    bkash_number                        TEXT CHECK (bkash_number ~ '^01[3-9][0-9]{8}$'),
    bkash_account_type                  TEXT CHECK (bkash_account_type IN ('PERSONAL', 'MERCHANT', 'AGENT')),
    nagad_enabled                       BOOLEAN     NOT NULL DEFAULT FALSE,
    nagad_number                        TEXT CHECK (nagad_number ~ '^01[3-9][0-9]{8}$'),
    nagad_account_type                  TEXT CHECK (nagad_account_type IN ('PERSONAL', 'MERCHANT', 'AGENT')),
    payment_instructions                TEXT,
    payment_window_hours                INT         NOT NULL DEFAULT 24 CHECK (payment_window_hours BETWEEN 1 AND 168),
    store_open                          BOOLEAN     NOT NULL DEFAULT TRUE,
    store_closed_message                TEXT,
    updated_by                          BIGINT REFERENCES admin_users (id) ON DELETE SET NULL,
    updated_at                          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT store_settings_bkash_number_required CHECK (NOT bkash_enabled OR bkash_number IS NOT NULL),
    CONSTRAINT store_settings_nagad_number_required CHECK (NOT nagad_enabled OR nagad_number IS NOT NULL)
);
INSERT INTO store_settings (id, business_name) VALUES (1, 'My Shop');

-- ---------------------------------------------------------------
-- Orders
-- ---------------------------------------------------------------
CREATE TABLE orders (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_number          TEXT        NOT NULL UNIQUE,      -- e.g. ORD-261201-7K3QX9 (not secret)
    tracking_token_hash   BYTEA       NOT NULL UNIQUE,      -- SHA-256 of the secret tracking token
    idempotency_key       UUID        UNIQUE,               -- blocks double-submitted checkouts
    status                TEXT        NOT NULL DEFAULT 'PENDING_PAYMENT' CHECK (status IN (
                              'PENDING_PAYMENT', 'PAYMENT_SUBMITTED', 'PAYMENT_VERIFIED', 'CONFIRMED',
                              'PROCESSING', 'SHIPPED', 'DELIVERED', 'CANCELLED', 'PAYMENT_REJECTED')),
    payment_method        TEXT        NOT NULL CHECK (payment_method IN ('BKASH', 'NAGAD')),
    customer_name         TEXT        NOT NULL CHECK (length(btrim(customer_name)) BETWEEN 2 AND 100),
    customer_phone        TEXT        NOT NULL CHECK (customer_phone ~ '^01[3-9][0-9]{8}$'),
    shipping_address      TEXT        NOT NULL,
    district              TEXT        NOT NULL,
    area                  TEXT,
    customer_note         TEXT,
    subtotal_paisa        BIGINT      NOT NULL CHECK (subtotal_paisa >= 0),
    delivery_charge_paisa BIGINT      NOT NULL CHECK (delivery_charge_paisa >= 0),
    total_paisa           BIGINT      NOT NULL,
    payment_due_at        TIMESTAMPTZ NOT NULL,
    stock_released_at     TIMESTAMPTZ,                      -- set once; guards against double restore
    cancelled_at          TIMESTAMPTZ,
    cancellation_reason   TEXT,
    admin_note            TEXT,
    customer_ip           INET,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT orders_total_matches CHECK (total_paisa = subtotal_paisa + delivery_charge_paisa)
);
CREATE INDEX orders_status_created_idx ON orders (status, created_at DESC);
CREATE INDEX orders_created_at_idx     ON orders (created_at DESC);
CREATE INDEX orders_customer_phone_idx ON orders (customer_phone);
CREATE INDEX orders_pending_due_idx    ON orders (payment_due_at) WHERE status = 'PENDING_PAYMENT';

CREATE TABLE order_items (
    id                       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id                 BIGINT NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    product_id               BIGINT NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    product_name             TEXT   NOT NULL,               -- snapshot
    product_slug             TEXT   NOT NULL,               -- snapshot
    product_image_key        TEXT,                          -- snapshot
    unit_price_paisa         BIGINT NOT NULL CHECK (unit_price_paisa >= 0),
    regular_unit_price_paisa BIGINT NOT NULL,
    quantity                 INT    NOT NULL CHECK (quantity BETWEEN 1 AND 100),
    line_total_paisa         BIGINT NOT NULL,
    CONSTRAINT order_items_unique_product UNIQUE (order_id, product_id),
    CONSTRAINT order_items_line_total CHECK (line_total_paisa = unit_price_paisa * quantity),
    CONSTRAINT order_items_regular_ge_unit CHECK (regular_unit_price_paisa >= unit_price_paisa)
);
CREATE INDEX order_items_product_id_idx ON order_items (product_id);

CREATE TABLE order_status_events (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id      BIGINT      NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    from_status   TEXT,
    to_status     TEXT        NOT NULL,
    actor_type    TEXT        NOT NULL CHECK (actor_type IN ('CUSTOMER', 'ADMIN', 'SYSTEM')),
    admin_user_id BIGINT REFERENCES admin_users (id) ON DELETE SET NULL,
    note          TEXT,                                     -- internal; never shown publicly
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX order_status_events_order_id_idx ON order_status_events (order_id, created_at);

-- ---------------------------------------------------------------
-- Payments (manual bKash / Nagad)
-- ---------------------------------------------------------------
CREATE TABLE payments (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id         BIGINT      NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    method           TEXT        NOT NULL CHECK (method IN ('BKASH', 'NAGAD')),
    transaction_id   TEXT        NOT NULL CHECK (transaction_id ~ '^[A-Z0-9]{6,20}$'),
    sender_phone     TEXT        NOT NULL CHECK (sender_phone ~ '^01[3-9][0-9]{8}$'),
    amount_paisa     BIGINT      NOT NULL CHECK (amount_paisa > 0),
    screenshot_key   TEXT,                                  -- private storage, admin-only
    status           TEXT        NOT NULL DEFAULT 'PENDING_VERIFICATION'
                                 CHECK (status IN ('PENDING_VERIFICATION', 'VERIFIED', 'REJECTED')),
    submitted_ip     INET,
    reviewed_by      BIGINT REFERENCES admin_users (id) ON DELETE RESTRICT,
    reviewed_at      TIMESTAMPTZ,
    rejection_reason TEXT,
    admin_note       TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payments_review_fields CHECK (
        (status = 'PENDING_VERIFICATION' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR (status <> 'PENDING_VERIFICATION' AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)),
    CONSTRAINT payments_rejection_reason CHECK (status <> 'REJECTED' OR rejection_reason IS NOT NULL)
);
-- At most one live (pending or verified) payment per order.
CREATE UNIQUE INDEX payments_one_live_per_order ON payments (order_id)
    WHERE status IN ('PENDING_VERIFICATION', 'VERIFIED');
-- The same transaction ID cannot be reused for two orders.
CREATE UNIQUE INDEX payments_transaction_key ON payments (method, transaction_id)
    WHERE status <> 'REJECTED';
CREATE INDEX payments_status_created_idx ON payments (status, created_at);

-- ---------------------------------------------------------------
-- Inventory ledger
-- ---------------------------------------------------------------
CREATE TABLE inventory_movements (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id      BIGINT      NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    order_id        BIGINT REFERENCES orders (id) ON DELETE RESTRICT,
    admin_user_id   BIGINT REFERENCES admin_users (id) ON DELETE SET NULL,
    movement_type   TEXT        NOT NULL CHECK (movement_type IN (
                        'INITIAL_STOCK', 'MANUAL_ADJUSTMENT', 'ORDER_RESERVED', 'ORDER_RELEASED')),
    quantity_change INT         NOT NULL CHECK (quantity_change <> 0),
    stock_after     INT         NOT NULL CHECK (stock_after >= 0),
    note            TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT inventory_movements_order_link CHECK (
        (movement_type IN ('ORDER_RESERVED', 'ORDER_RELEASED')) = (order_id IS NOT NULL))
);
CREATE INDEX inventory_movements_product_idx ON inventory_movements (product_id, created_at DESC);
-- Each order can reserve and release a product at most once.
CREATE UNIQUE INDEX inventory_movements_order_once ON inventory_movements (order_id, product_id, movement_type)
    WHERE order_id IS NOT NULL;

-- ---------------------------------------------------------------
-- Audit log (append-only)
-- ---------------------------------------------------------------
CREATE TABLE audit_logs (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    admin_user_id BIGINT REFERENCES admin_users (id) ON DELETE SET NULL,
    action        TEXT        NOT NULL,                     -- e.g. payment.verify, product.update
    entity_type   TEXT        NOT NULL,
    entity_id     BIGINT,
    metadata      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    ip_address    INET,
    user_agent    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_entity_idx ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX audit_logs_admin_idx  ON audit_logs (admin_user_id, created_at DESC);

-- updated_at triggers
CREATE TRIGGER admin_users_set_updated_at    BEFORE UPDATE ON admin_users    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER categories_set_updated_at     BEFORE UPDATE ON categories     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER products_set_updated_at       BEFORE UPDATE ON products       FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER store_settings_set_updated_at BEFORE UPDATE ON store_settings FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER orders_set_updated_at         BEFORE UPDATE ON orders         FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER payments_set_updated_at       BEFORE UPDATE ON payments       FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS inventory_movements;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS order_status_events;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS store_settings;
DROP TABLE IF EXISTS product_images;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS categories;
DROP TABLE IF EXISTS admin_sessions;
DROP TABLE IF EXISTS admin_users;
DROP FUNCTION IF EXISTS set_updated_at();
