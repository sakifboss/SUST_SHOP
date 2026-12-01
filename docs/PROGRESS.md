# Progress

Claude Code updates this file at the end of every phase. Tick items only after they are built **and verified**.

## Status

| Phase | Goal | Status |
| --- | --- | --- |
| 1 | Architecture, schema, API plan | Done (see PLAN.md, migration tested on PostgreSQL 16) |
| 2 | Project foundation + Docker + migrations | Done |
| 3 | Admin auth + catalog APIs (backend) | Done |
| 4 | Storefront: home, listing, details, search, cart | Done |
| 5 | Checkout, payment submission, WhatsApp, tracking | Done |
| 6 | Admin dashboard (all admin pages) | Done |
| 7 | Tests, security review, deploy, README | Done |

## Phase checklists

### Phase 2 — Foundation
- [x] Versions checked and pinned (see "Pinned versions")
- [x] Monorepo folders
- [x] Go: config, slog, pgxpool, httpx, base middleware, `/health`, graceful shutdown
- [x] goose embedded migrations + `cmd/admin migrate`, `create-admin`
- [x] Next.js + Tailwind + shadcn/ui + next-intl + api-client + rewrites
- [x] Dockerfiles, docker-compose.yml, .env.example, Makefile
- [x] Verified: compose stack healthy, migration applied, web loads, `/api/v1/health` = 200, admin created via CLI

### Phase 3 — Auth + catalog APIs
- [x] Argon2id, sessions, CSRF, login lockout, rate limit, auth middleware
- [x] Storage interface + local driver + image validation
- [x] Categories: public + admin endpoints
- [x] Products: public (search/filter/sort/pagination/related) + admin (CRUD, archive, images)
- [x] Settings GET/PUT/logo + public `/store`
- [x] Inventory: adjustments, movements, low stock (+ `ReserveForOrder` / `ReleaseForOrder` for phase 5)
- [x] Audit log writes
- [x] Tests run and green (`go test ./...`, 12 packages, real Postgres)

### Phase 4 — Storefront
- [x] `cmd/admin seed` (9 brief categories + 6 sub-categories, 30 BD products incl. sale / low stock / out of stock / Bangla names, generated images, settings; refuses production and non-empty catalogs)
- [x] Layout, Header, Footer, Navbar, SearchBar, WhatsApp button, store-closed banner, language switch (en/bn cookie)
- [x] Home sections (hero, categories, best sellers, featured, promo, new arrivals, discounts)
- [x] /products, /categories/[slug], /products/[slug] (gallery, related, generateMetadata), real 404s
- [x] Cart store (Zustand + localStorage), CartDrawer, /cart with `POST /checkout/quote` (problems + fix actions, district delivery)
- [x] Skeleton, empty, error states; every UI string via next-intl (116 keys, en = bn)
- [x] Tests run and green (Go quote + seed tests; Vitest 57 tests); click-through at 375 px and 1280 px with zero console errors

### Phase 5 — Checkout & payment
- [x] Quote + order creation (one transaction, row locks in id order, snapshots, Crockford order number with retry, token hash only, Idempotency-Key, 10/hour/IP)
- [x] Payment submission (multipart, TrxID normalize + duplicate check, private screenshot, → PAYMENT_SUBMITTED, 5/10 min/IP)
- [x] Tracking endpoint (masked phone, no notes/ids, no-store, noindex) + page; /checkout; /order/success
- [x] Status machine `CanTransition(from, to, actor)` + table test of all 324 combinations
- [x] WhatsApp message builder (PLAN §10)
- [x] Expiry job (ticker from cmd/api, SKIP LOCKED batches, stock released once, stops on shutdown)
- [x] Tests run and green (Go: concurrency 10 parallel orders for stock 1 → exactly 1 created; Vitest 95); full browser checkout with seed data

### Phase 6 — Admin
- [x] Login, guard (redirect with safe `next`), sidebar/header (mobile sheet), logout; CSRF token in memory from /auth/me
- [x] Dashboard stats + recent orders + payments waiting for verification
- [x] Products (DataTable, filters, low-stock badge, create/edit, taka→paisa, images upload/reorder/delete, stock adjustment + history, archive), categories (tree, dialog, image, activate, delete with 409 message)
- [x] Orders list (search, status, Dhaka date range) / details (items, payments, timeline with notes, allowed next statuses only, cancel with reason, new tracking link, call/WhatsApp customer)
- [x] Payments verify / verify & confirm / reject (reason), screenshot viewer, amount mismatch highlight + acknowledgement, "check your own account" reminder
- [x] Settings (all fields, logo, delivery charges in taka, payment numbers/types/instructions, store open/closed), reports (day/week/month chart, totals, top products)
- [x] Tests run and green (Go: every PATCH pair, verify/reject, stats, Dhaka buckets, screenshot auth; Vitest 107); browser click-through of every admin page with zero console errors

### Phase 7 — Hardening & deploy
- [x] Full test suite + E2E checkout green (Go 16 packages incl. `services/api/tests` flow + security; Vitest 107; Playwright checkout → admin verify → CONFIRMED)
- [x] Security review checklist (PLAN §9) verified — see "Security review" below
- [x] Performance pass (EXPLAIN on 5k products / 10k orders; new index migration 00002; next/image AVIF/WebP for /uploads; immutable cache for /uploads; storefront revalidate 60 s, /store 30 s)
- [x] docker-compose.prod.yml + Caddyfile + backup/restore scripts (smoke-tested locally in production mode, backup → damage → restore verified)
- [x] README complete

## Security review (phase 7, PLAN §9 + golden rules)

| Check | How it is verified |
| --- | --- |
| Auth + CSRF on every admin mutation | `tests/security_test.go` walks the chi router: every `/admin/*` route → 401 without session; every mutation → 403 without `X-CSRF-Token` and 403 from a foreign `Origin` |
| Public surface is fixed | route inventory test (12 public routes) |
| No sensitive fields in public JSON | tracking/product/store/category responses scanned for full phones, notes, IPs, storage keys, screenshots, password/token hashes; tracking key allowlist test |
| Rate limits | login 5/min, orders 10/h, payment 5/10 min, tracking 60/min, quote 60/min — tested with limits on; keyed by the proxy-resolved client IP |
| Body limits | JSON 1 MB → 413 (tested on quote and orders), multipart 6 MB, images 5 MB / 6000 px, content sniffing (fake .png → 415) |
| SQL | parameterized everywhere; sort columns via whitelist maps (`publicSorts`, `adminSorts`, report `periods`); `ILIKE` input escaped |
| Cookies in production | `__Host-admin_session; Path=/; HttpOnly; Secure; SameSite=Lax`, HSTS, no CORS, dev origin refused (test + live prod smoke test) |
| Secrets required in production | config refuses to start without `DATABASE_URL` / `CSRF_SECRET`, with the dev secret, or with an http site URL (tests) |
| Generic errors | 500s return a generic message + request id; causes only in logs (tests); tokens masked in logs, query strings never logged |
| Proxy trust | `X-Forwarded-For` only from `TRUSTED_PROXY_CIDRS` (prod: the compose subnet); Caddy overwrites client-sent XFF |
| Dependencies | `govulncheck ./...` → no vulnerabilities (with toolchain go1.26.11; go1.26.4 stdlib had 19); `npm audit --omit=dev` → 0 |

## Performance (phase 7, 5k products / 10k orders / 25k items, EXPLAIN ANALYZE)

| Query | Plan | Time |
| --- | --- | --- |
| Storefront listing (newest, visible) | `products_active_created_idx` | 0.65 ms |
| Search `ILIKE` | seq scan at 5k rows (cheaper); `products_name_trgm_idx` bitmap scan confirmed usable | 2.0 ms |
| Admin order list + latest payment | `orders_created_at_idx` + **new** `payments_order_created_idx` (was a seq scan per row) | 0.8 ms |
| Orders by status | index | 0.08 ms |
| Admin search by phone/name/number | seq scan (OR with ILIKE) | 6.9 ms — acceptable; add trigram indexes on `orders` if it grows past ~100k |
| Expiry job | `orders_pending_due_idx` | 0.04 ms |
| Tracking lookup | `orders_tracking_token_hash_key` | 0.07 ms |

## Pinned versions (checked 2026-12-01)

| Area | Package | Version |
| --- | --- | --- |
| Go toolchain | go.mod `go` / Docker `golang` | 1.26 / 1.26.11-alpine3.24 |
| Go | chi/v5 · pgx/v5 · goose/v3 · validator/v10 · httprate · cors | 5.5.0 · 5.13.0 · 3.30.2 · 10.30.6 · 0.16.1 · 1.2.2 |
| Go | x/crypto · x/image · x/term · google/uuid | 0.59.0 · 0.48.0 · 0.48.0 · 1.6.0 |
| DB | postgres image | 18.7-alpine3.24 |
| Node | Docker `node` | 24.23.0-alpine3.24 (local dev: Node ≥ 20.19) |
| Web | next · react / react-dom · typescript | 16.4.6 · 19.3.1 · 6.0.3 |
| Web | tailwindcss / @tailwindcss/postcss · shadcn · cn · radix-ui · lucide-react | 4.3.5 · 4.23.1 · 0.4.0 · 1.8.1 · 1.85.0 |
| Web | next-intl · zustand · react-hook-form · @hookform/resolvers · zod · sonner | 4.16.2 · 5.1.0 · 7.92.0 · 7.0.10 · 4.6.7 · 2.0.8 |
| Test | vitest · jsdom · @testing-library/react · jest-dom · @playwright/test | 4.1.12 · 29.1.1 · 16.3.3 · 6.9.1 · 1.65.1 |
| Lint | eslint · eslint-config-next | 9.39.5 · 16.4.6 |

## Implemented endpoints

| Method | Path | Phase |
| --- | --- | --- |
| GET | `/api/v1/health` | 2 |
| GET | `/uploads/*` (public images, immutable cache) | 3 |
| GET | `/api/v1/store` | 3 |
| GET | `/api/v1/categories` · `/api/v1/categories/{slug}` | 3 |
| GET | `/api/v1/products` (`q, category, sort, on_sale, featured, page, page_size`) · `/api/v1/products/{slug}` | 3 |
| POST | `/api/v1/admin/auth/login` (5/min/IP) · `/admin/auth/logout` · GET `/admin/auth/me` | 3 |
| GET/POST | `/api/v1/admin/categories` · PUT/DELETE `/admin/categories/{id}` · POST `/admin/categories/{id}/image` | 3 |
| GET/POST | `/api/v1/admin/products` (`q, category_id, status, low_stock, featured, sort`) · GET/PUT/DELETE `/admin/products/{id}` | 3 |
| POST | `/api/v1/admin/products/{id}/images` · DELETE `/admin/products/{id}/images/{imageId}` · PATCH `/admin/products/{id}/images/order` | 3 |
| POST | `/api/v1/admin/products/{id}/stock-adjustments` · GET `/admin/products/{id}/stock-movements` · GET `/admin/inventory/low-stock` | 3 |
| GET/PUT | `/api/v1/admin/settings` · POST `/admin/settings/logo` | 3 |
| POST | `/api/v1/checkout/quote` (60/min/IP, saves nothing) | 4 |
| POST | `/api/v1/orders` (`Idempotency-Key` header, 10/hour/IP) | 5 |
| POST | `/api/v1/orders/{tracking_token}/payment` (multipart, 5/10 min/IP) | 5 |
| GET | `/api/v1/orders/track/{tracking_token}` (60/min/IP) | 5 |
| GET | `/api/v1/admin/orders` · GET `/admin/orders/{id}` · PATCH `/admin/orders/{id}/status` · POST `/admin/orders/{id}/tracking-link` | 6 |
| GET | `/api/v1/admin/payments` · GET `/admin/payments/{id}` · GET `/admin/payments/{id}/screenshot` · POST `.../verify` · POST `.../reject` | 6 |
| GET | `/api/v1/admin/dashboard/stats` · `/admin/reports/sales` · `/admin/reports/top-products` | 6 |

## Web pages

| Path | Phase |
| --- | --- |
| `/` · `/products` · `/categories/[slug]` · `/products/[slug]` · `/cart` | 4 |
| `/checkout` · `/order/success` · `/order/track/[token]` | 5 |
| `/admin/login` · `/admin` · `/admin/orders` · `/admin/orders/[id]` · `/admin/payments` · `/admin/products` · `/admin/products/create` · `/admin/products/[id]/edit` · `/admin/categories` · `/admin/settings` · `/admin/reports` | 6 |

## Decisions log
- 2026-12-01: Money in integer paisa; two delivery rates (inside/outside Dhaka); rejection is terminal; 24 h payment window; feature-module Go layout; opaque sessions + HMAC CSRF.
- 2026-12-01 (phase 2): Dev postgres is published on host port **5433** (5432 is often taken by a local PostgreSQL install).
- 2026-12-01 (phase 2): Version exceptions — TypeScript 6.0.3 instead of 7.x (TS 7 is the native port; Next's type-check needs the JS API); ESLint 9.39.5 instead of 10 (eslint-plugin-react / eslint-plugin-import do not support 10 yet); Vitest 4 / jsdom 29 / jest-dom 6.9.1 so tests run on Node 20.19+ as well as 24 (Vitest 5 / jsdom 31 need Node 22+).
- 2026-12-01 (phase 2): No Next.js Cache Components: every page reads the locale cookie; we use the classic `fetch` revalidate model.
- 2026-12-01 (phase 2): The API container migrates on start (`api -migrate`, goose with a Postgres advisory lock). Runtime image is `scratch` with static binaries, user 65532; `api -healthcheck` powers the Docker healthcheck.
- 2026-12-01 (phase 2): Next.js rewrites `/api/*` and `/uploads/*` to the API in every environment (Caddy routes them first in production; this keeps `next/image` optimization of `/uploads` working).
- 2026-12-01 (phase 2): Go DB tests: each test gets a fresh database cloned from a migrated template (`internal/testutil`).
- 2026-12-01 (phase 3): Locked account → `429 ACCOUNT_LOCKED` (wrong password / unknown user → identical `401 INVALID_CREDENTIALS`). On the 5th failure the counter resets and `locked_until` is set.
- 2026-12-01 (phase 3): Login also checks the `Origin` allowlist (login CSRF). Missing `Origin` falls back to the `Referer` origin; neither → 403.
- 2026-12-01 (phase 3): Non-Latin category names get `c-<random6>` slugs (products use `p-<random6>` per PLAN). Auto slugs get `-2`, `-3`… on conflict; an explicitly typed slug that is taken → `409 SLUG_TAKEN`. PUT without `slug` keeps the current slug (links do not break on rename).
- 2026-12-01 (phase 3): Upload fields: `image` (single: category, logo) and `images` (one or more, product). Max 10 images per product. The first image (sort_order 0) is the primary image. Deleted image files are kept if an order item snapshot still references them.
- 2026-12-01 (phase 3): `PUT /admin/products/{id}` with `stock_quantity` → 422 `use_stock_adjustment`. Stock adjustment `note` is required. Product list `discount_percent` is floored (never overstates a discount).
- 2026-12-01 (phase 4): The quote accepts only `product_id` + `quantity` (+ `district`); unknown fields → 400. "Price changed" is detected in the browser by comparing the server unit price with the cart snapshot; the customer must accept the new price before checkout. Quote subtotal counts only orderable lines; `available_quantity` is only returned for `INSUFFICIENT_STOCK`.
- 2026-12-01 (phase 4): `loading.tsx` skeletons live in the `(store)/(browse)` route group (home, /products). Product and category pages have no streaming boundary above them so `notFound()` returns a real HTTP 404 (with a loading boundary Next.js streams and the status is already 200).
- 2026-12-01 (phase 4): Fonts: Geist (Latin) + Noto Sans Bengali, combined in `--font-sans`. Proceeding to checkout does not require a district on the cart page (the checkout form asks for it, prefilled from the cart).
- 2026-12-01 (phase 5): Status machine actors: `CUSTOMER`, `ADMIN` (PATCH), `ADMIN_PAYMENT` (payment verify/reject endpoints), `SYSTEM` (expiry). Only `ADMIN_PAYMENT` can enter PAYMENT_VERIFIED / PAYMENT_REJECTED, so PATCH can never fake a payment decision. Stored `actor_type` is ADMIN for both admin actors.
- 2026-12-01 (phase 5): `POST /orders` without a valid UUID `Idempotency-Key` → 400 `IDEMPOTENCY_KEY_REQUIRED`. Closed store → 409 `STORE_CLOSED`. Disabled method → 422 `payment_method: not_available`. A replay returns `order_number` but never the tracking token.
- 2026-12-01 (phase 5): Payment after `payment_due_at` → 409 `PAYMENT_DEADLINE_PASSED` (even if the expiry job has not run yet). `amount_paisa` is stored as typed; a mismatch with the total is shown to the admin, not rejected. The tracking response includes the customer's own TrxID and amount (not the sender phone or screenshot).
- 2026-12-01 (phase 5): Order number date uses Asia/Dhaka. The browser keeps the last order and up to 10 recent orders (number + token) in localStorage so /order/success survives a reload; the cart is cleared only after `201`. Idempotency-Key is generated once per checkout page and rotated only after a 422 (nothing was written).
- 2026-12-01 (phase 6): Admin UI is English-only (the shop owner's tool); order status badges reuse the storefront translations. Customer-facing text stays fully en/bn.
- 2026-12-01 (phase 6): Cancelling an order needs a reason (422 `REASON_REQUIRED`), releases stock once, and closes a still-pending payment as REJECTED ("Order cancelled: <reason>") so it cannot hang forever. Verify/reject lock the order row first, then the payment row; a reviewed payment → 409 `PAYMENT_NOT_PENDING`.
- 2026-12-01 (phase 6): Sales report: `period=day|week|month` (weeks start Monday), `from`/`to` are inclusive Asia/Dhaka dates (defaults: 30 days / 12 weeks / 12 months), zero-filled, max 400 daily buckets. Chart is a small CSS bar chart (no chart library dependency).
- 2026-12-01 (phase 6): Admin images are uploaded one file per request (each request ≤ 6 MB, PLAN §8). Payment screenshots are shown with a plain `<img>` (cookie-protected, never through the Next image optimizer or any cache).
- 2026-12-01 (phase 7): New migration `00002_payments_order_created_idx.sql` (index only; `00001_init.sql` untouched). `go.mod` pins `toolchain go1.26.11` so every build uses a patched standard library.
- 2026-12-01 (phase 7): Production compose project is `bdshop-prod` (separate volumes from dev), fixed subnet `BDSHOP_SUBNET` (default 172.30.10.0/24) used as `TRUSTED_PROXY_CIDRS`; Postgres has no published port; Caddy serves `/uploads` from the storage volume read-only. `PUBLIC_SITE_URL` defaults to `https://$SITE_DOMAIN`.
- 2026-12-01 (phase 7): E2E runs against the compose stack; its global setup seeds an empty catalog and creates a fresh admin with a random password via the real CLI.
- 2026-12-01 (post-MVP): Free demo deploy (Neon + Render + Vercel) documented in `docs/DEPLOY-FREE.md`. New CLI command `admin seed-remote --site URL --username USER [--refresh-images]`: adds the `seed` demo catalog to a running shop **through the admin API** (login + Origin + CSRF exactly like the browser), so pictures are stored by the server that serves them. Categories/products are matched by name (re-runnable); store settings are never changed; plain http only for localhost. `--refresh-images` re-uploads demo pictures (new first, then old deleted) for hosts with an ephemeral disk such as Render free.
- 2026-12-01 (phase 3): Public category JSON has no internal ids (slug is the identifier); product cards keep `id` because the cart/order API needs `product_id` (PLAN §7).

## Known issues
- Seed data has no orders, so "Best sellers" falls back to newest until real orders exist.
- `make` is not installed on the development PC used to build this; the Makefile targets were verified by running their exact commands.
