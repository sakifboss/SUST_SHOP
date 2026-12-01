# Progress

Claude Code updates this file at the end of every phase. Tick items only after they are built **and verified**.

## Status

| Phase | Goal | Status |
| --- | --- | --- |
| 1 | Architecture, schema, API plan | Done (see PLAN.md, migration tested on PostgreSQL 16) |
| 2 | Project foundation + Docker + migrations | Done |
| 3 | Admin auth + catalog APIs (backend) | Done |
| 4 | Storefront: home, listing, details, search, cart | Done |
| 5 | Checkout, payment submission, WhatsApp, tracking | Not started |
| 6 | Admin dashboard (all admin pages) | Not started |
| 7 | Tests, security review, deploy, README | Not started |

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
- [ ] Quote + order creation (transaction, locks, idempotency)
- [ ] Payment submission (multipart, private screenshot)
- [ ] Tracking endpoint + page, success page
- [ ] WhatsApp link builder
- [ ] Expiry job
- [ ] Tests run and green (incl. concurrency test)

### Phase 6 — Admin
- [ ] Login, guard, sidebar/header
- [ ] Dashboard stats
- [ ] Products, categories, inventory pages
- [ ] Orders list/details/status
- [ ] Payments verify/reject + screenshot
- [ ] Settings, reports
- [ ] Tests run and green

### Phase 7 — Hardening & deploy
- [ ] Full test suite + E2E checkout green
- [ ] Security review checklist (PLAN §9) verified
- [ ] Performance pass (indexes used, image sizes, caching)
- [ ] docker-compose.prod.yml + Caddyfile + backup script
- [ ] README complete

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

## Web pages

| Path | Phase |
| --- | --- |
| `/` · `/products` · `/categories/[slug]` · `/products/[slug]` · `/cart` | 4 |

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
- 2026-12-01 (phase 3): Public category JSON has no internal ids (slug is the identifier); product cards keep `id` because the cart/order API needs `product_id` (PLAN §7).

## Known issues
- Until phase 5, "Proceed to checkout" links to `/checkout`, which does not exist yet (404).
- Seed data has no orders, so "Best sellers" falls back to newest until real orders exist.
