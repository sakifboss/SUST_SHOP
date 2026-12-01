# BD Shop — Architecture & Plan (Phase 1 output)

This is the source of truth for the MVP. Schema: `services/api/migrations/00001_init.sql`.

---

## 1. Scope

### MVP includes
- Storefront: home (hero, featured categories, best sellers, featured, new arrivals, discounts, promo banner), product listing
  with search / category filter / sort / pagination, product details with gallery + related products, category pages.
- Cart in the browser (Zustand + localStorage), server-side quote before checkout.
- Guest checkout with BD phone validation, district-based delivery charge.
- Manual bKash / Nagad payment: instructions + exact amount, payment submission (TrxID, sender phone, amount, optional screenshot).
- WhatsApp click-to-chat (`wa.me`) with a pre-filled order message. Customer presses Send.
- Secure order tracking link with status timeline.
- Admin: login/logout, dashboard stats, products (CRUD, archive, images, stock), categories (CRUD, image, activate),
  orders (list, search, filter, details, status changes, cancel), payments (verify / reject, screenshot view),
  inventory (low stock, adjustments, movement history), business settings, sales reports (day/week/month) + top products.
- Security: Argon2id, HttpOnly session cookie, CSRF, rate limits, upload validation, audit log.
- Unpaid-order expiry job (auto-cancel + stock release).
- Docker Compose dev stack, production compose with Caddy, README.
- Tests for core business logic, API integration tests, one E2E checkout test.

### Out of MVP scope (do not build now)
- Product variants (size/color), customer accounts, COD, coupons, refunds/returns flow, multi-vendor,
  S3 storage driver (interface only), admin 2FA, role-based permissions (column exists, all admins equal),
  email/SMS notifications, Bangla content fields per product (UI labels are translatable; content is one field).

---

## 2. Assumptions

| Topic | Decision |
| --- | --- |
| Money | Integer paisa everywhere. ৳1,250.50 = `125050`. |
| Delivery charge | Two rates in settings: inside Dhaka (default ৳60) and outside Dhaka (default ৳120). District `Dhaka` → inside rate. |
| Payment rejected | Terminal. Stock released. Customer places a new order. |
| Unpaid orders | `payment_window_hours` (default 24). Expired `PENDING_PAYMENT` orders are auto-cancelled by the system. `PAYMENT_SUBMITTED` is never auto-cancelled. |
| Category depth | Max 2 levels (parent → child). |
| Slugs | `^[a-z0-9]+(-[a-z0-9]+)*$`. Auto-generated from English names; for non-Latin names generate `p-<random6>` unless the admin types one. |
| Language | UI strings via next-intl dictionaries `messages/en.json`, `messages/bn.json`; locale from a cookie, no URL prefix. Default locale: `en`. |
| Time | Stored UTC (`TIMESTAMPTZ`). Reports group by `Asia/Dhaka` day. |
| Total sales | Sum of `total_paisa` for orders in `PAYMENT_VERIFIED, CONFIRMED, PROCESSING, SHIPPED, DELIVERED`. |
| Revenue | Same orders, `subtotal_paisa` only (delivery excluded). |
| Completed orders | `DELIVERED`. |
| Pending orders | `PENDING_PAYMENT, PAYMENT_SUBMITTED, PAYMENT_VERIFIED, CONFIRMED, PROCESSING`. |
| First admin | Created by CLI `go run ./cmd/admin create-admin`. No default password. |

---

## 3. Architecture

```
Browser ──HTTPS──> Caddy ──/api/*──────> Go API ──pgx──> PostgreSQL
                     │                     └──files──> storage (volume)
                     ├──/uploads/*──> served from public storage volume
                     └──everything else──> Next.js ──(server-side fetch, internal URL)──> Go API
```

- One domain in production → no CORS, simple cookies. CORS allowlist only for local dev (`http://localhost:3000`).
- Next.js customer pages are Server Components (SEO; revalidate ~60 s). They call the API via `API_INTERNAL_URL` (e.g. `http://api:8080`).
- Admin pages are client components that call `/api/v1/admin/*` from the browser with the session cookie (`credentials: 'include'`).
- Dev: Next.js rewrites `/api/*` and `/uploads/*` to the Go API so the browser still sees one origin.
- Storage: `Storage` interface with `Put`, `Delete`, `Open`, `PublicURL`. Local driver with two roots:
  `public/` (product, category, logo images — served at `/uploads/...`) and `private/` (payment screenshots — only via admin endpoint).

---

## 4. Folder structure

```
bd-shop/
├── apps/web/
│   ├── app/
│   │   ├── (store)/                     # customer layout: Header, Footer, CartDrawer
│   │   │   ├── page.tsx                 # /
│   │   │   ├── products/page.tsx        # /products
│   │   │   ├── products/[slug]/page.tsx
│   │   │   ├── categories/[slug]/page.tsx
│   │   │   ├── cart/page.tsx
│   │   │   ├── checkout/page.tsx
│   │   │   └── order/success/page.tsx, order/track/[token]/page.tsx
│   │   ├── admin/
│   │   │   ├── login/page.tsx
│   │   │   └── (panel)/                 # AdminSidebar + AdminHeader, auth guard
│   │   │       ├── page.tsx             # /admin dashboard
│   │   │       ├── products/, products/create/, products/[id]/edit/
│   │   │       ├── categories/, orders/, orders/[id]/, payments/, settings/, reports/
│   │   ├── layout.tsx, error.tsx, not-found.tsx
│   ├── components/{ui,store,admin,shared}/
│   ├── hooks/  lib/  services/  stores/  schemas/  messages/  types/
│   ├── tests/  e2e/  public/  Dockerfile
├── services/api/
│   ├── cmd/api/main.go                  # HTTP server
│   ├── cmd/admin/main.go                # CLI: migrate, create-admin
│   ├── internal/
│   │   ├── config/
│   │   ├── platform/{database,httpx,middleware,security,storage,validate}/
│   │   ├── auth/ catalog/ order/ payment/ inventory/ settings/ report/ audit/
│   │   └── server/                      # router wiring
│   ├── migrations/                      # embedded with go:embed
│   ├── tests/                           # API integration tests
│   └── go.mod, Dockerfile
├── infra/caddy/Caddyfile
├── docs/PLAN.md, docs/PROGRESS.md
├── docker-compose.yml, docker-compose.prod.yml
├── .env.example, Makefile, README.md
```

Components required (names fixed): Header, Footer, Navbar, SearchBar, CategoryCard, ProductCard, ProductGrid, PriceDisplay,
QuantitySelector, CartDrawer, CartSummary, CheckoutForm, PaymentSelector, OrderStatusBadge, AdminSidebar, AdminHeader,
DataTable, DashboardStatCard, ConfirmationDialog — plus skeleton, empty and error states.

---

## 5. Key decisions

| Topic | Decision |
| --- | --- |
| IDs | Internal `BIGINT` identity. Public identifiers: slug, order number, tracking token. |
| Enums | `TEXT` + `CHECK` (not Postgres ENUM). Mirror them as Go constants and TS union types. |
| Sessions | Opaque 32-byte random token in cookie; DB stores SHA-256. Absolute expiry 7 days, idle timeout 12 h (`last_seen_at`). |
| Cookie | Prod: `__Host-admin_session; HttpOnly; Secure; SameSite=Lax; Path=/`. Dev (http): `admin_session` without Secure. |
| CSRF | `csrf_token = base64url(HMAC-SHA256(CSRF_SECRET, session_token))`, returned by login and `/auth/me`. Required as `X-CSRF-Token` on admin POST/PUT/PATCH/DELETE + `Origin` must be in allowlist. |
| Passwords | Argon2id, PHC string format, params from OWASP guidance (m=19 MiB, t=2, p=1 or stronger). Dummy hash on unknown user. |
| Login lockout | 5 failed attempts → `locked_until = now() + 15 min`. Rate limit 5/min/IP. |
| Search | `pg_trgm` GIN index + `ILIKE '%q%'` on product name (works for Bangla and English). |
| Best selling | Sum of `order_items.quantity` for orders in sales statuses (see §2), computed in SQL. |
| Order number | `ORD-YYMMDD-XXXXXX`, 6 chars Crockford base32 (no I, L, O, U). Retry on unique conflict. Not secret. |
| Tracking token | 32 bytes `crypto/rand` → base64url (43 chars). Store SHA-256 only. Returned once at order creation. |
| Idempotency | `Idempotency-Key` (UUID) header on `POST /orders`. Replay → `409 ORDER_ALREADY_PLACED` with `order_number`. |
| Logging | slog JSON, request id per request. Mask tracking tokens in paths and phone numbers. |
| Images | Max 5 MB, JPEG/PNG/WebP, sniff magic bytes + `image.DecodeConfig` (`golang.org/x/image/webp` for WebP), max 6000×6000, random UUID names. |

---

## 6. Business flows

### 6.1 Order creation — `POST /api/v1/orders`
Request: `{ items: [{product_id, quantity}], customer_name, customer_phone, shipping_address, district, area?, customer_note?, payment_method }`
+ `Idempotency-Key` header. Prices in the request are ignored (none are accepted).

1. Validate: 1–50 items, quantity 1–100, merge duplicate product ids, normalize phone (§8), store open, payment method enabled.
2. Idempotency check.
3. `BEGIN`; `SELECT ... FROM products WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id FOR UPDATE`.
4. Each product must exist, be active, its category active, and `stock_quantity >= quantity`. Otherwise `409 INSUFFICIENT_STOCK`
   with `details: [{product_id, requested, available}]` or `422 PRODUCT_UNAVAILABLE`.
5. `unit_price = COALESCE(sale_price_paisa, regular_price_paisa)`; subtotal; delivery charge from settings by district;
   `payment_due_at = now() + payment_window_hours`.
6. Insert order, order_items (name/slug/primary image/price snapshots), decrement stock, insert `ORDER_RESERVED` movements,
   insert `order_status_events` (`PENDING_PAYMENT`, actor `CUSTOMER`).
7. `COMMIT`. Response `201`: `order_number, tracking_token, status, subtotal_paisa, delivery_charge_paisa, total_paisa,
   payment_method, payment_account {number, account_type, instructions}, payment_due_at, items`.

### 6.2 Payment submission — `POST /api/v1/orders/{tracking_token}/payment`
`multipart/form-data`: `transaction_id`, `sender_phone`, `amount_paisa`, optional `screenshot`.
- Order must be `PENDING_PAYMENT` (else `409`). Method = the order's `payment_method`.
- TrxID: trim, uppercase, `^[A-Z0-9]{6,20}$`. Duplicate live TrxID → `409 DUPLICATE_TRANSACTION`.
- Screenshot → private storage. Insert payment `PENDING_VERIFICATION`; order → `PAYMENT_SUBMITTED`; status event. One transaction.

### 6.3 Payment review (admin)
- **Verify** `POST /admin/payments/{id}/verify` `{note?, confirm_order?: bool, acknowledge_amount_mismatch?: bool}`:
  if `amount_paisa != order.total_paisa` and not acknowledged → `422 AMOUNT_MISMATCH`.
  Payment → `VERIFIED` (`reviewed_by`, `reviewed_at`), order `PAYMENT_SUBMITTED → PAYMENT_VERIFIED`; if `confirm_order` also `→ CONFIRMED`.
  Status events + audit log. One transaction.
- **Reject** `POST /admin/payments/{id}/reject` `{reason}` (required): payment → `REJECTED`, order → `PAYMENT_REJECTED`,
  release stock (§6.5), status event + audit. One transaction.

### 6.4 Order status machine
```
PENDING_PAYMENT   → PAYMENT_SUBMITTED (customer submits payment)
                  → CANCELLED (admin, or SYSTEM when payment_due_at passed)
PAYMENT_SUBMITTED → PAYMENT_VERIFIED (admin verify) | PAYMENT_REJECTED (admin reject) | CANCELLED (admin)
PAYMENT_VERIFIED  → CONFIRMED | CANCELLED
CONFIRMED         → PROCESSING | CANCELLED
PROCESSING        → SHIPPED | CANCELLED
SHIPPED           → DELIVERED
DELIVERED, CANCELLED, PAYMENT_REJECTED → terminal
```
`PATCH /admin/orders/{id}/status` only allows admin transitions that are not payment-driven
(`→ CONFIRMED, PROCESSING, SHIPPED, DELIVERED, CANCELLED`). `PAYMENT_VERIFIED` / `PAYMENT_REJECTED` only via payment endpoints.
Anything else → `409 INVALID_STATUS_TRANSITION`. Implement the table as a pure Go function and unit-test every pair.
Cancel after payment was verified: allowed; refund happens outside the system (admin writes it in the note).

### 6.5 Stock release (cancel, reject, expiry)
1. `UPDATE orders SET stock_released_at = now() WHERE id = $1 AND stock_released_at IS NULL RETURNING id` — 0 rows → skip stock.
2. Lock products by id order, add quantities back, insert `ORDER_RELEASED` movements.
3. Same transaction as the status change.

### 6.6 Expiry job
Goroutine ticker every 5 min (configurable): select `PENDING_PAYMENT` orders with `payment_due_at < now()`
`FOR UPDATE SKIP LOCKED LIMIT 50`, cancel each with actor `SYSTEM`, release stock. Stops cleanly on shutdown (context).

### 6.7 Manual stock adjustment
`POST /admin/products/{id}/stock-adjustments` `{quantity_change (non-zero int), note}`. Lock row, apply, reject if result < 0
(`422`), insert `MANUAL_ADJUSTMENT` movement + audit. Product create with stock > 0 inserts an `INITIAL_STOCK` movement.
`PUT /admin/products/{id}` does NOT change stock.

---

## 7. API (all under `/api/v1`)

Response shapes:
```json
{ "data": { } }
{ "data": [ ], "meta": { "page": 1, "page_size": 20, "total": 134, "total_pages": 7 } }
{ "error": { "code": "VALIDATION_FAILED", "message": "Some fields are invalid.", "fields": { "customer_phone": "invalid_bd_phone" }, "request_id": "..." } }
```
Status codes: 200, 201, 204, 400 malformed, 401 no session, 403 CSRF/inactive, 404, 409 conflict/state/stock/duplicate,
413 too large, 415 bad type, 422 validation, 429 rate limit, 500 generic. JSON `snake_case`, money `*_paisa` integers,
times RFC 3339 UTC. Pagination `page` (≥1), `page_size` (default 20, max 100). Field error values are machine codes for i18n.

### Public
| Method | Path | Notes |
| --- | --- | --- |
| GET | `/health` | DB ping |
| GET | `/store` | Public settings: business_name, logo_url, contact_phone, whatsapp_number, address, delivery charges, enabled methods (number, account type, instructions), store_open, store_closed_message |
| GET | `/categories` | Active tree |
| GET | `/categories/{slug}` | Category + children |
| GET | `/products` | `q, category (slug, includes children), sort=newest\|price_asc\|price_desc\|best_selling, on_sale, featured, page, page_size` |
| GET | `/products/{slug}` | Details, images, `related` (up to 8, same category) |
| POST | `/checkout/quote` | `{items, district}` → current prices, per-item problems, subtotal, delivery, total. Saves nothing. |
| POST | `/orders` | §6.1 |
| POST | `/orders/{tracking_token}/payment` | §6.2 |
| GET | `/orders/track/{tracking_token}` | order_number, status, timeline (to_status + created_at only), items, totals, masked phone, district, payment method, latest payment status (+ rejection_reason), payment instructions when `PENDING_PAYMENT`, payment_due_at |

Product card fields: `id, slug, name, primary_image_url, regular_price_paisa, sale_price_paisa, discount_percent, in_stock, stock_quantity (only if ≤ low_stock_threshold, else omitted)`.

### Admin (session cookie + CSRF on mutations)
| Method | Path |
| --- | --- |
| POST | `/admin/auth/login` · POST `/admin/auth/logout` · GET `/admin/auth/me` |
| GET/POST | `/admin/products` · GET/PUT/DELETE `/admin/products/{id}` (DELETE = archive) |
| POST | `/admin/products/{id}/images` · DELETE `/admin/products/{id}/images/{imageId}` · PATCH `/admin/products/{id}/images/order` |
| POST | `/admin/products/{id}/stock-adjustments` · GET `/admin/products/{id}/stock-movements` · GET `/admin/inventory/low-stock` |
| GET/POST | `/admin/categories` · PUT/DELETE `/admin/categories/{id}` (DELETE = soft; 409 if it has products or children) · POST `/admin/categories/{id}/image` |
| GET | `/admin/orders` (`q` = order number / phone / name, `status`, `from`, `to`) · GET `/admin/orders/{id}` · PATCH `/admin/orders/{id}/status` `{status, note}` |
| POST | `/admin/orders/{id}/tracking-link` (new token, old one invalid, returns full URL) |
| GET | `/admin/payments` (`status`) · GET `/admin/payments/{id}` · GET `/admin/payments/{id}/screenshot` · POST `.../verify` · POST `.../reject` |
| GET/PUT | `/admin/settings` · POST `/admin/settings/logo` |
| GET | `/admin/dashboard/stats` · GET `/admin/reports/sales?period=day\|week\|month&from&to` · GET `/admin/reports/top-products?from&to&limit` |

---

## 8. Validation rules

- **BD phone**: strip spaces/dashes; accept `+8801…`, `8801…`, `01…`; normalize to `01XXXXXXXXX`; must match `^01[3-9][0-9]{8}$`.
  Same rule in Go and in a shared Zod schema.
- **WhatsApp number in settings**: stored as `8801XXXXXXXXX`.
- Name 2–100 chars, address 10–500, note ≤ 500, district from a fixed list of the 64 districts (`lib/districts.ts` + Go list).
- JSON body ≤ 1 MB (`DisallowUnknownFields`), multipart ≤ 6 MB.

## 9. Security checklist
Rate limits: login 5/min/IP; `POST /orders` 10/hour/IP; payment submit 5/10 min/IP; tracking 60/min/IP; quote 60/min/IP.
Trust `X-Forwarded-For` only from the configured proxy (`TRUSTED_PROXY_CIDRS`). Headers: `X-Content-Type-Options: nosniff`,
`frame-ancestors 'none'`, `Referrer-Policy: no-referrer` + `noindex` on tracking pages. Mask phone in public responses (`017****5678`).
500s return generic message + request_id. Audit actions: `auth.login`, `auth.login_failed`, `auth.logout`, `payment.verify`,
`payment.reject`, `order.status_change`, `order.tracking_link_regenerated`, `product.create|update|archive`, `product.image_*`,
`category.*`, `stock.adjust`, `settings.update`.

## 10. WhatsApp message (frontend `lib/whatsapp.ts`)
`https://wa.me/<whatsapp_number>?text=<encodeURIComponent(message)>`
```
Assalamu Alaikum, I have placed an order.
Order: ORD-261201-7K3QX9
Name: Rahim Uddin
Total: ৳1,120.00
Payment: bKash
TrxID: 8N7A6B5C4D            (only if submitted)
Items:
- Miniket Rice 5kg x 2
Track: https://<site>/order/track/<token>
```
Button text: "Open WhatsApp — you will press Send". Never say the message was sent.

## 11. Environment variables (`.env.example`)
`APP_ENV, API_PORT, DATABASE_URL, TEST_DATABASE_URL, CSRF_SECRET, CORS_ALLOWED_ORIGINS, PUBLIC_SITE_URL,
STORAGE_DIR, TRUSTED_PROXY_CIDRS, EXPIRY_JOB_INTERVAL, NEXT_PUBLIC_SITE_URL, API_INTERNAL_URL, POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB, SITE_DOMAIN`
