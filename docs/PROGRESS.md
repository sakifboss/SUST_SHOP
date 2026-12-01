# Progress

Claude Code updates this file at the end of every phase. Tick items only after they are built **and verified**.

## Status

| Phase | Goal | Status |
| --- | --- | --- |
| 1 | Architecture, schema, API plan | Done (see PLAN.md, migration tested on PostgreSQL 16) |
| 2 | Project foundation + Docker + migrations | Not started |
| 3 | Admin auth + catalog APIs (backend) | Not started |
| 4 | Storefront: home, listing, details, search, cart | Not started |
| 5 | Checkout, payment submission, WhatsApp, tracking | Not started |
| 6 | Admin dashboard (all admin pages) | Not started |
| 7 | Tests, security review, deploy, README | Not started |

## Phase checklists

### Phase 2 — Foundation
- [ ] Versions checked and pinned
- [ ] Monorepo folders
- [ ] Go: config, slog, pgxpool, httpx, base middleware, `/health`, graceful shutdown
- [ ] goose embedded migrations + `cmd/admin migrate`, `create-admin`
- [ ] Next.js + Tailwind + shadcn/ui + next-intl + api-client + rewrites
- [ ] Dockerfiles, docker-compose.yml, .env.example, Makefile
- [ ] Verified: `make dev` → all healthy, migration applied, web loads, `/api/v1/health` = 200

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

## Implemented endpoints
(list here as they are built)

## Decisions log
- 2026-12-01: Money in integer paisa; two delivery rates (inside/outside Dhaka); rejection is terminal; 24 h payment window; feature-module Go layout; opaque sessions + HMAC CSRF.

## Known issues
(none yet)
