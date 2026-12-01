# Claude Code prompts — BD Shop MVP

## How to use

1. Create an empty folder (e.g. `bd-shop`), `git init`, and copy everything from this kit into it:
   `CLAUDE.md`, `docs/PLAN.md`, `docs/PROGRESS.md`, `services/api/migrations/00001_init.sql`, this file.
2. Make sure Docker, Go, Node.js (LTS) and Git are installed.
3. Open Claude Code in that folder. `CLAUDE.md` is read automatically.
4. Run the phases **in order**, one per session:
   - Paste the phase prompt. Let it plan first (plan mode: Shift+Tab), read the plan, then approve.
   - When the phase is done, check its report, run the app yourself, and make sure it committed.
   - Type `/clear` before the next phase. PROGRESS.md carries the memory between sessions.
5. If something breaks, use the "Fix" prompt at the bottom. If a session gets long, use `/compact`.

---

## Phase 2 — Foundation

```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md fully. We are doing PHASE 2 (foundation). Do not build features from later phases.

Goal: a running skeleton. `make dev` starts postgres, api and web; the migration is applied; /api/v1/health returns 200; the web home page renders a placeholder.

Tasks:
1. Check current stable versions of Go, Next.js, React, Tailwind, shadcn/ui, next-intl, zustand, react-hook-form, zod, chi, pgx v5, goose v3, validator v10, httprate, PostgreSQL image. Pin exact versions. List them in docs/PROGRESS.md.
2. Create the folder structure from PLAN.md §4 (only folders/files this phase needs; no empty placeholder code).
3. Go (services/api):
   - internal/config: load + validate env (PLAN §11); APP_ENV=production refuses to start without CSRF_SECRET and DATABASE_URL.
   - internal/platform/database: pgxpool setup, ping with retry on startup, `DBTX` interface, `WithTx(ctx, pool, fn)` helper (rollback on error/panic).
   - internal/platform/httpx: JSON response helpers matching PLAN §7 shapes, error type with code/status/fields, decoder (1 MB limit, DisallowUnknownFields), pagination parsing.
   - internal/platform/middleware: request id, slog request logger (mask tracking tokens), recoverer, security headers, CORS (dev allowlist), real-IP from trusted proxy only.
   - migrations embedded via go:embed; goose runs them. `cmd/admin` with `migrate up|down|status` and `create-admin --email --username --name` (reads the password twice without echo, min 12 chars). create-admin needs password hashing, so implement Argon2id now in internal/platform/security (PHC string format, params per PLAN §5) with tests.
   - cmd/api: server with timeouts, graceful shutdown on SIGINT/SIGTERM, GET /api/v1/health (pings DB).
4. Next.js (apps/web): TypeScript strict, Tailwind, shadcn/ui init, lucide-react, next-intl with cookie locale (en default, bn dictionary present), `lib/api-client.ts` (typed fetch wrapper: server uses API_INTERNAL_URL, browser uses relative /api; parses the error shape), `lib/money.ts` (paisa → "৳1,250.50", integer only) with unit tests, rewrites for /api/* and /uploads/* to the API in dev, root layout, placeholder home page.
5. Docker: services/api/Dockerfile (multi-stage, non-root, static binary), apps/web/Dockerfile (multi-stage, standalone output, non-root), docker-compose.yml (postgres with healthcheck + named volume, api depends on healthy db and runs migrations on start, web, storage volume). .env.example with every variable and safe dev defaults. Makefile targets from CLAUDE.md.
6. Tests: security (Argon2id hash/verify, wrong password, PHC parse), httpx (error JSON shape, decoder limits), money.ts. Also a migration test: apply up, down, up against TEST_DATABASE_URL.

Verify: run `docker compose up --build`, curl /api/v1/health, open the web page, run `make test`. Create an admin with the CLI and confirm the row exists (hash starts with $argon2id$).
Then update docs/PROGRESS.md and README "How to run", commit, and give me the report (built / how to run / how to test / next).
```

---

## Phase 3 — Admin auth + catalog APIs (backend only)

```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md. Phase 2 is done. We are doing PHASE 3: admin authentication and catalog/settings/inventory APIs. Backend only.

Build:
1. internal/auth: login (email OR username, lowercase), logout, me. Sessions per PLAN §5 (32-byte token, SHA-256 in DB, 7 d absolute, 12 h idle, last_seen_at update at most once per minute). Lockout after 5 failures for 15 min; dummy Argon2id verify on unknown user. Rate limit login 5/min/IP. Cookie names/flags per PLAN §5 (dev vs prod). CSRF token = HMAC per PLAN §5; middleware requires X-CSRF-Token + allowed Origin on admin mutations. Admin auth middleware puts the admin in context. Audit auth events.
2. internal/platform/storage: Storage interface (Put, Delete, Open, PublicURL) + local driver with public/ and private/ roots. Image validation helper: 5 MB, sniff bytes, DecodeConfig (jpeg, png, webp via golang.org/x/image/webp), max 6000x6000, UUID names, path like products/2026/12/<uuid>.webp. Never trust client filename.
3. internal/catalog:
   - Public: GET /categories (active tree), GET /categories/{slug}, GET /products (q via ILIKE + trigram, category slug incl. children, sort newest|price_asc|price_desc|best_selling, on_sale, featured, pagination), GET /products/{slug} (images, related up to 8). Product card fields exactly as PLAN §7. Archived/inactive products and products in inactive categories are hidden.
   - Admin: categories CRUD + image upload; max depth 2; DELETE refuses with 409 if products or children exist. Products CRUD, archive (soft delete), multi-image upload, delete image, reorder images. Slug generation per PLAN §2. Creating a product with stock > 0 writes an INITIAL_STOCK movement in the same tx.
4. internal/inventory: stock adjustment endpoint, movement history, low-stock list (PLAN §6.7). Write it so order code (Phase 5) can reuse reserve/release functions with a pgx.Tx — implement ReserveForOrder and ReleaseForOrder now (PLAN §6.1 step 3–6 stock part, §6.5) with tests, even though no endpoint calls them yet.
5. internal/settings: GET/PUT /admin/settings, POST /admin/settings/logo, public GET /store (only public fields).
6. internal/audit: Write(ctx, tx, action, entity, id, metadata) used by all admin mutations.
7. Wire routes in internal/server with chi route groups: public, admin (auth + CSRF).

Tests (real Postgres, each test in its own transaction or fresh schema):
- auth: login ok, wrong password, lockout, logout invalidates session, expired session, CSRF missing → 403, wrong Origin → 403.
- categories: create, depth limit, slug conflict, delete with products → 409, inactive hidden publicly.
- products: create/update/archive, sale >= regular → 422, search in English and Bangla, each sort order, pagination meta, related.
- inventory: adjustment, negative result → 422, ReserveForOrder insufficient stock, ReleaseForOrder twice → stock restored once.
- uploads: reject a .png file that is really text; reject > 5 MB.
Run everything. Give me curl examples for login (with cookie jar + CSRF header), create category, create product, upload image, list products.
Update PROGRESS.md (endpoints list too), commit, report.
```

---

## Phase 4 — Storefront

```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md. Phases 2–3 are done. We are doing PHASE 4: the customer storefront (no checkout yet).

First add a dev seed command (`cmd/admin seed`) that inserts the 9 example categories from the original brief (Food & Restaurant, Grocery, Fruits & Vegetables, Fashion, Electronics, Beauty & Cosmetics, Home & Lifestyle, Daily Essentials, Other Products), ~30 realistic BD products (some on sale, some low stock, some out of stock, a few Bangla names) with generated placeholder images, and sensible store settings. Refuse to run when APP_ENV=production.

Build (mobile-first, accessible, clean Shopify-like look; use shadcn/ui; every user-facing string through next-intl):
1. Store layout: Header (logo, business name, SearchBar, category Navbar, cart icon with count), Footer (contact, address, links), floating WhatsApp contact button (wa.me from /store settings). Store-closed banner when store_open = false.
2. Home `/`: hero banner, featured categories (CategoryCard), best-selling, featured, new arrivals, discount products, promo banner. Server Components fetching the API.
3. `/products`: ProductGrid of ProductCard (image, name, PriceDisplay with regular/sale/discount %, availability, Add to Cart, details link), search, category filter, sort, pagination via URL search params, skeletons, empty state.
4. `/categories/[slug]`: same grid filtered, child category chips, 404 for unknown slug.
5. `/products/[slug]`: image gallery, name, description, PriceDisplay, stock availability, QuantitySelector (max = stock, max 100), Add to Cart, related products; generateMetadata for SEO.
6. Cart: Zustand store with persist (localStorage) holding product_id, slug, name, image, unit price snapshot, quantity; CartDrawer; `/cart` page with CartSummary. On /cart call POST /checkout/quote (implement this endpoint now in the Go order module: it saves nothing) and show current server prices, delivery estimate (district select), and per-item problems (price changed, out of stock, unavailable) with a fix action. "Proceed to checkout" disabled while problems exist.
7. Error boundaries, not-found pages, loading.tsx skeletons.

Tests: Vitest + Testing Library for ProductCard, PriceDisplay (discount math from paisa), QuantitySelector limits, cart store (add/remove/increase/decrease/persist/merge same product), cart page problem rendering (mock quote). Go tests for /checkout/quote (prices from DB, ignores nothing from client except ids/qty, delivery by district, problems list).
Run tests, `npm run build`, `npx tsc --noEmit`, and click through the pages on a 375px wide viewport and desktop. Update PROGRESS.md, commit, report with screenshots if you can take them.
```

---

## Phase 5 — Checkout, manual payment, WhatsApp, tracking

```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md. Phases 2–4 are done. We are doing PHASE 5. Follow PLAN §6.1, §6.2, §6.4, §6.5, §6.6, §8, §10 exactly.

Backend (internal/order, internal/payment):
1. POST /orders with idempotency, row locks in id order, snapshots, order number (Crockford base32, retry on conflict), tracking token (store SHA-256 only), payment_due_at, status event, response per PLAN §6.1. Rate limit 10/hour/IP.
2. POST /orders/{tracking_token}/payment (multipart): validation, duplicate TrxID → 409, screenshot to private storage, order → PAYMENT_SUBMITTED, all in one tx. Rate limit.
3. GET /orders/track/{tracking_token}: response per PLAN §7; wrong token → 404 with no hint; masked phone; no internal data.
4. Status machine as a pure function `CanTransition(from, to, actor)` + table-driven tests for every pair.
5. Expiry job (PLAN §6.6) started from cmd/api with context cancellation.

Frontend:
6. `/checkout`: CheckoutForm (React Hook Form + Zod: name, BD phone with normalization, address, district select of 64 districts, area, notes), order summary from the quote (name, qty, unit price, subtotal, delivery, grand total), PaymentSelector (only enabled methods). Generate an Idempotency-Key once per checkout attempt; disable submit while pending. Handle 409 stock errors by sending the user back to the cart with the problem shown.
7. `/order/success`: order number, exact amount to send, the bKash/Nagad number + account type + instructions with copy buttons, "Send Money" vs "Payment" hint based on account type, payment deadline, the tracking link (copy), WhatsApp button (PLAN §10), and the payment submission form (TrxID, sender phone, amount prefilled with total, optional screenshot with client-side type/size check). Save {order_number, token, created_at} to localStorage "recent orders". Clear the cart only after the order is created.
8. `/order/track/[token]`: OrderStatusBadge, timeline, items, totals, payment status, rejection reason, payment form if still PENDING_PAYMENT, WhatsApp button. `noindex`, Referrer-Policy no-referrer.

Tests (must run):
- Price calculation ignores client prices; delivery inside/outside Dhaka; totals match.
- Insufficient stock → 409 and nothing written.
- CONCURRENCY: stock = 1, fire 10 parallel order requests for it → exactly 1 succeeds, stock ends at 0, no negative stock.
- Idempotency replay → 409, still one order.
- Payment submission: wrong state → 409, duplicate TrxID → 409, bad file → 415/413, success → PAYMENT_SUBMITTED.
- Tracking: wrong token 404, response has no admin note / full phone.
- Expiry job: expired PENDING_PAYMENT gets CANCELLED + stock restored once; PAYMENT_SUBMITTED untouched; running twice changes nothing.
- Frontend: checkout Zod schema (phone formats), payment form validation, whatsapp.ts message builder (with and without TrxID, URL-encoding of Bangla text).
Run all tests. Do a full manual checkout in the browser with the seed data. Update PROGRESS.md, commit, report.
```

---

## Phase 6 — Admin dashboard

```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md. Phases 2–5 are done. We are doing PHASE 6: the admin UI plus the remaining admin APIs (orders, payments, dashboard, reports, tracking-link regeneration).

Backend first:
1. GET /admin/orders (search by order number/phone/name, status filter, date range, pagination), GET /admin/orders/{id} (items, payments, timeline with notes, customer info), PATCH /admin/orders/{id}/status (PLAN §6.4 rules; CANCELLED releases stock), POST /admin/orders/{id}/tracking-link.
2. GET /admin/payments, GET /admin/payments/{id} (include order total and an amount_matches flag), GET /admin/payments/{id}/screenshot (stream from private storage with correct content type, no-store cache), POST verify / reject per PLAN §6.3.
3. GET /admin/dashboard/stats (definitions in PLAN §2), GET /admin/reports/sales (day/week/month buckets in Asia/Dhaka, zero-filled), GET /admin/reports/top-products.
4. Audit log on every mutation.

Frontend (`/admin/*`, client components, DataTable built on shadcn table with server-side pagination/sort/filter via URL params):
5. /admin/login (React Hook Form + Zod), auth guard in the (panel) layout (redirect to login on 401), store csrf_token in memory from /auth/me and send X-CSRF-Token on every mutation, logout. AdminSidebar + AdminHeader, responsive.
6. /admin: DashboardStatCards (total orders, total sales, revenue, pending orders, pending payment verifications, completed orders, total products, low-stock products) + recent orders + pending payments list.
7. /admin/products (DataTable, filters, low-stock badge), /admin/products/create and /[id]/edit (form, category select, prices in taka input converted to paisa with integer math only, multi-image upload with preview, reorder, delete, stock adjustment dialog with note, movement history), archive with ConfirmationDialog.
8. /admin/categories: list as tree, create/edit dialog, image upload, activate/deactivate, delete with ConfirmationDialog and the 409 message shown.
9. /admin/orders and /admin/orders/[id]: filters, OrderStatusBadge, allowed next-status buttons only, cancel with reason, regenerate tracking link (copy), customer WhatsApp/phone links.
10. /admin/payments: tabs by status, side panel with TrxID, sender, amount vs total (mismatch highlighted), screenshot viewer, Verify / Verify & Confirm / Reject (reason required), clear reminder text: "Check this TrxID in your own bKash/Nagad account before verifying."
11. /admin/settings: all business settings, logo upload, delivery charges in taka, payment numbers + account type + instructions, enable toggles, store open/closed, payment window hours.
12. /admin/reports: sales chart (day/week/month), totals, top products table.

Tests:
- Go: verify (match, mismatch without ack → 422, with ack ok, confirm_order), reject (stock restored once), status PATCH every allowed/forbidden pair, cancel after verify, stats definitions on fixed data, sales report bucket boundaries at Dhaka midnight, screenshot endpoint requires auth.
- Web: login form, CSRF header added by the admin api client, payment review panel (mismatch warning), product form price conversion (e.g. "1250.50" → 125050, rejects 3 decimals).
Run all tests, build, and click through every admin page. Update PROGRESS.md, commit, report.
```

---

## Phase 7 — Tests, security review, deployment, README

```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md. Phases 2–6 are done. We are doing PHASE 7: hardening and deployment. Fix every problem you find; do not just list them.

1. Test gaps: run the full suite, add missing tests for anything in PLAN §6 without coverage. Add API integration tests in services/api/tests that start the real router against a test DB and run a full flow: admin creates product → customer quotes → orders → submits payment → admin verifies & confirms → ships → delivers; and a reject flow that restores stock.
2. E2E (Playwright): one checkout test from home → product → cart → checkout → success page → payment submission → tracking page shows PAYMENT_SUBMITTED; then admin login → verify payment → tracking page shows CONFIRMED. Runs against docker compose.
3. Security review against PLAN §9 and CLAUDE.md golden rules. Go through every route and confirm: auth + CSRF on admin mutations, rate limits, body limits, upload checks, no sensitive fields in public JSON (write a test that asserts the public tracking/product JSON keys), SQL only parameterized, sort whitelist, cookie flags in production mode, secrets required in production, error messages generic. Run `govulncheck ./...` and `npm audit --omit=dev`; fix or document.
4. Performance: EXPLAIN the product listing, search and admin order list queries on ~5k seeded products / ~10k orders; confirm indexes are used; add indexes via a NEW migration only if needed. Next.js image optimization for product images, cache headers for /uploads, revalidate settings.
5. Deployment: docker-compose.prod.yml (caddy, web, api, postgres; volumes for db, storage, caddy data; restart policies; no exposed db port), infra/caddy/Caddyfile (SITE_DOMAIN, automatic HTTPS, /api/* → api, /uploads/* → file_server from the public storage volume with long cache, everything else → web, security headers, request body limit), scripts/backup.sh (pg_dump + storage tarball with retention) and a restore guide.
6. README: what it is, features, architecture diagram (text), local setup, env vars table, create first admin, seed data, running tests, deployment on a VPS step by step, backup/restore, how manual payment verification works for the shop owner, known limitations (from PLAN "Out of MVP scope").
Run everything one last time from a clean clone (`git clone` into a temp dir, `make dev`, `make test`, `make e2e`). Update PROGRESS.md (all phases), commit, and give me the final report with the exact commands I need to deploy.
```

---

## Utility prompts

**Resume after a break / new session**
```text
Read CLAUDE.md, docs/PLAN.md and docs/PROGRESS.md. Tell me in 5 lines where the project stands, what is half-done, and what the next step is. Then run the test suite and report the real result before changing anything.
```

**Fix a bug**
```text
Bug: <what I did> → <what I expected> → <what happened> (paste error/log).
Find the root cause first and explain it in 3 lines. Write a failing test that reproduces it, then fix it, run the related tests and the full suite, update PROGRESS.md "Known issues" if relevant, and commit.
```

**Review a phase before moving on**
```text
Review the work of Phase <N> against docs/PLAN.md and CLAUDE.md golden rules as a strict senior reviewer. List concrete problems (file:line, why it matters, fix). Then fix them, run tests, and commit.
```

**Context getting long**
```text
Summarize for docs/PROGRESS.md: completed phases, current folder structure (top 2 levels), database state (migrations applied), implemented endpoints, remaining tasks, important decisions. Write it to the file, commit, then I will /clear.
```
