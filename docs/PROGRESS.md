# Progress

Claude Code updates this file at the end of every phase. Tick items only after they are built **and verified**.

## Status

| Phase | Goal | Status |
| --- | --- | --- |
| 1 | Architecture, schema, API plan | Done (see PLAN.md, migration tested on PostgreSQL 16) |
| 2 | Project foundation + Docker + migrations | Done |
| 3 | Admin auth + catalog APIs (backend) | Not started |
| 4 | Storefront: home, listing, details, search, cart | Not started |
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
- [ ] Argon2id, sessions, CSRF, login lockout, rate limit, auth middleware
- [ ] Storage interface + local driver + image validation
- [ ] Categories: public + admin endpoints
- [ ] Products: public (search/filter/sort/pagination/related) + admin (CRUD, archive, images)
- [ ] Settings GET/PUT/logo + public `/store`
- [ ] Inventory: adjustments, movements, low stock
- [ ] Audit log writes
- [ ] Tests run and green

### Phase 4 — Storefront
- [ ] Layout, Header, Footer, Navbar, SearchBar, WhatsApp button
- [ ] Home sections
- [ ] /products, /categories/[slug], /products/[slug]
- [ ] Cart store, CartDrawer, /cart, quote endpoint used
- [ ] Skeleton, empty, error states; i18n labels
- [ ] Tests run and green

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

## Decisions log
- 2026-12-01: Money in integer paisa; two delivery rates (inside/outside Dhaka); rejection is terminal; 24 h payment window; feature-module Go layout; opaque sessions + HMAC CSRF.
- 2026-12-01 (phase 2): Dev postgres is published on host port **5433** (5432 is often taken by a local PostgreSQL install).
- 2026-12-01 (phase 2): Version exceptions — TypeScript 6.0.3 instead of 7.x (TS 7 is the native port; Next's type-check needs the JS API); ESLint 9.39.5 instead of 10 (eslint-plugin-react / eslint-plugin-import do not support 10 yet); Vitest 4 / jsdom 29 / jest-dom 6.9.1 so tests run on Node 20.19+ as well as 24 (Vitest 5 / jsdom 31 need Node 22+).
- 2026-12-01 (phase 2): No Next.js Cache Components: every page reads the locale cookie; we use the classic `fetch` revalidate model.
- 2026-12-01 (phase 2): The API container migrates on start (`api -migrate`, goose with a Postgres advisory lock). Runtime image is `scratch` with static binaries, user 65532; `api -healthcheck` powers the Docker healthcheck.
- 2026-12-01 (phase 2): Next.js rewrites `/api/*` and `/uploads/*` to the API in every environment (Caddy routes them first in production; this keeps `next/image` optimization of `/uploads` working).
- 2026-12-01 (phase 2): Go DB tests: each test gets a fresh database cloned from a migrated template (`internal/testutil`).

## Known issues
(none yet)
