# BD Shop (SUST_SHOP)

A complete online shop for **one business in Bangladesh** that sells many kinds of products
(groceries, fashion, electronics, …). Customers browse, add to cart and check out **without an account**.
They pay **manually with bKash or Nagad** (Send Money / Payment / Cash Out to the shop's number) and type in the
transaction ID. The shop owner checks each payment in their own bKash/Nagad account and confirms the order.
No payment gateway, no WhatsApp Business API — customers can open WhatsApp with a pre-filled order message.

- Design: [docs/PLAN.md](docs/PLAN.md) · Progress and decisions: [docs/PROGRESS.md](docs/PROGRESS.md)
- Backend: Go 1.26 (chi, pgx, goose) · Frontend: Next.js 16, React 19, Tailwind 4, shadcn/ui, next-intl (English/বাংলা) · PostgreSQL 18 · Caddy

## Features

**Customers** — home page (hero, categories, best sellers, featured, new arrivals, discounts) · product search
(English and Bangla), category pages, sorting, filters · product pages with gallery and related products · cart
saved in the browser, re-priced by the server · guest checkout with Bangladeshi phone validation and 64 districts ·
delivery charge inside/outside Dhaka · exact payment instructions with copy buttons · TrxID / screenshot submission ·
private tracking link with a status timeline · WhatsApp click-to-chat · English / বাংলা.

**Shop owner (admin, `/admin`)** — dashboard (sales, revenue, pending orders, payments to verify, low stock) ·
payment review (TrxID, amount vs total, screenshot, verify / verify & confirm / reject) · orders (search, filters,
status changes, cancel with reason, new tracking link) · products (prices in taka, images, stock adjustments with
history, archive) · categories (2 levels, images) · settings (business, delivery charges, bKash/Nagad numbers, store
open/closed, logo) · sales reports (day/week/month in Bangladesh time) and top products.

**Safety built in** — prices and totals are always computed by the server in integer paisa · stock is locked
during checkout (no overselling, tested with 10 parallel orders for the last item) · double-clicks never create two
orders (Idempotency-Key) · unpaid orders are cancelled automatically after the payment window and their stock is
returned exactly once · Argon2id passwords, HttpOnly session cookie, CSRF protection, login lockout and rate limits ·
customer phone numbers are masked on public pages · payment screenshots are private · audit log of every admin action.

## Architecture

```
                 ┌──────────────────── server (Docker Compose) ───────────────────┐
 Browser ─HTTPS─▶│ Caddy ──/api/*──────▶ Go API ──pgx──▶ PostgreSQL              │
                 │   │                     │  └── expiry job (cancels unpaid)      │
                 │   ├─/uploads/*─▶ storage volume (public images, cached)        │
                 │   └─everything else─▶ Next.js ──server-side fetch──▶ Go API    │
                 └────────────────────────────────────────────────────────────────┘
```

- One domain: no CORS in production, simple cookies. Payment screenshots live in a private folder and are only
  served to logged-in admins.
- Go code is organized by feature (`internal/catalog`, `order`, `payment`, `inventory`, `auth`, `settings`,
  `report`, `audit`), each `handler → service → repository`. Shared code is in `internal/platform`.

```
apps/web/            Next.js app (app/(store), app/admin, components, lib, messages, tests, e2e)
services/api/        Go API (cmd/api, cmd/admin, internal/*, migrations, tests)
infra/caddy/         Caddyfile (production)
infra/postgres/      init script for the dev database
scripts/             backup.sh, restore.sh
docs/                PLAN.md, PROGRESS.md
```

## Run it locally

### Requirements

| Tool | Version | Notes |
| --- | --- | --- |
| Docker Desktop | 29+ | must be running |
| Go | 1.26+ | for Go tests (go.mod pins toolchain 1.26.11, downloaded automatically) |
| Node.js | 24 LTS (20.19+ works) | for web tests / hot reload |
| make | any | optional. Windows: `winget install ezwinports.make`, then use Git Bash |

### Start

```sh
cp .env.example .env          # optional: defaults work for local development
make up                       # = docker compose up --build -d  (postgres, api, web)
make create-admin EMAIL=owner@example.com USERNAME=owner NAME="Shop Owner"   # asks for a password (min 12 chars)
make seed                     # optional demo data: 9 categories, 30 products, store settings
```

- Shop: http://localhost:3000 · Admin: http://localhost:3000/admin · API health: http://localhost:8080/api/v1/health
- Dev Postgres: `localhost:5433` (user/password/db `bdshop`). 5433 avoids a clash with a locally installed PostgreSQL.
- Migrations run automatically when the API starts.

Without make (any shell): `docker compose up --build -d`, then
`docker compose exec api /app/admin create-admin --email … --username … --name "…"` and
`docker compose exec api /app/admin seed`. On Git Bash for Windows, prefix with `MSYS_NO_PATHCONV=1`.

### Hot reload (optional)

```sh
make db                                      # only postgres in Docker
cd services/api && go run ./cmd/api -migrate # API on :8080
cd apps/web && npm install && npm run dev    # http://localhost:3000 (proxies /api and /uploads to :8080)
```

### Commands

```
make up / make down / make logs   start (background) / stop (data kept) / follow logs
make migrate-up | migrate-down | migrate-status
make seed                         demo data (development only, empty catalog only)
go run ./cmd/admin seed-remote --site https://your-shop.example --username owner [--refresh-images]
                                  (from services/api) add the same demo catalog to a RUNNING shop
                                  through its admin API; asks for the password; safe to re-run
make test                         Go tests + web unit tests
make test-api                     Go tests (unit + integration, real Postgres)
make test-web                     Vitest
make e2e                          Playwright end-to-end test (stack must be running: make up)
make lint                         go vet, golangci-lint (if installed), eslint, tsc
make clean                        stop and DELETE local database and uploads
```

## Environment variables

| Variable | Used by | Default (dev) | Production |
| --- | --- | --- | --- |
| `APP_ENV` | api | `development` | `production` (set by docker-compose.prod.yml) |
| `API_PORT` | api | `8080` | `8080` |
| `DATABASE_URL` | api | local dev DB | **required** (built from `POSTGRES_*` in prod compose) |
| `TEST_DATABASE_URL` | Go tests | `…localhost:5433/bdshop_test` | — |
| `CSRF_SECRET` | api | dev value | **required**, ≥ 32 chars: `openssl rand -base64 48` |
| `CORS_ALLOWED_ORIGINS` | api | `http://localhost:3000` | ignored (single origin) |
| `PUBLIC_SITE_URL` | api, web | `http://localhost:3000` | `https://$SITE_DOMAIN` (must be https) |
| `STORAGE_DIR` | api | `./storage` | `/data/storage` (volume) |
| `TRUSTED_PROXY_CIDRS` | api | `172.16.0.0/12` | the compose network (`BDSHOP_SUBNET`) |
| `EXPIRY_JOB_INTERVAL` | api | `5m` | `5m` |
| `NEXT_PUBLIC_SITE_URL` | web | `http://localhost:3000` | `https://$SITE_DOMAIN` |
| `API_INTERNAL_URL` | web | `http://localhost:8080` | `http://api:8080` |
| `POSTGRES_USER` / `POSTGRES_PASSWORD` / `POSTGRES_DB` | postgres | `bdshop` | **set a strong password** |
| `POSTGRES_HOST_PORT` | dev compose | `5433` | — (no port in prod) |
| `SITE_DOMAIN` | caddy | — | **required**, e.g. `shop.example.com` |
| `CADDY_HTTP_PORT` / `CADDY_HTTPS_PORT` | prod compose | — | `80` / `443` |
| `BDSHOP_SUBNET` | prod compose | — | `172.30.10.0/24` (change only if it clashes) |

## Tests

```sh
make test-api    # cd services/api && go test ./...   (needs the dev postgres: make db)
make test-web    # cd apps/web && npm test
make e2e         # cd apps/web && npx playwright test (needs: make up; first time: npx playwright install chromium)
```

- **Go**: unit tests plus HTTP-level tests of every module against a real PostgreSQL. Each test gets its own fresh
  database cloned from a migrated template, so tests can commit and run in parallel. Highlights: 10 parallel orders
  for the last item → exactly one succeeds; every order status pair; idempotent replay; stock released exactly once;
  every admin route requires a session and CSRF; public JSON never contains private data; Dhaka-midnight report buckets.
  `services/api/tests` runs complete business flows through the real router.
- **Web**: Vitest + Testing Library (money math, schemas, cart store, cart problems, checkout/payment forms,
  WhatsApp message, admin client/forms).
- **E2E**: Playwright — home → product → cart → checkout → payment submitted → admin verifies → tracking shows Confirmed.

## Deploy on a VPS (step by step)

> Just want a free demo link (Neon + Render + Vercel, no server)? See [docs/DEPLOY-FREE.md](docs/DEPLOY-FREE.md).
> That setup is for demos only; use the VPS steps below for a real shop.

Target: Ubuntu 24.04, 2 GB RAM, Docker Engine with the compose plugin.

1. **DNS** — point an `A` record for your domain (and `www`) to the server's IP.
2. **Server** — install Docker (`curl -fsSL https://get.docker.com | sh`), open ports 80 and 443 in the firewall
   (`ufw allow 80,443/tcp && ufw allow 443/udp`). Keep SSH access; nothing else needs to be open.
3. **Code** — `git clone https://github.com/sakifboss/SUST_SHOP.git /opt/bdshop && cd /opt/bdshop`
4. **Secrets** — create `/opt/bdshop/.env` (never commit it):
   ```sh
   cat > .env <<EOF
   SITE_DOMAIN=shop.example.com
   POSTGRES_PASSWORD=$(openssl rand -base64 32 | tr -d '/+=')
   CSRF_SECRET=$(openssl rand -base64 48)
   EOF
   chmod 600 .env
   ```
5. **Start** — `docker compose -f docker-compose.prod.yml --env-file .env up -d --build`
   Caddy gets the HTTPS certificate automatically (the domain must already point to the server).
6. **First admin** — `docker compose -f docker-compose.prod.yml --env-file .env exec api /app/admin create-admin --email you@example.com --username owner --name "Your Name"`
7. **Settings** — log in at `https://shop.example.com/admin` → Settings: business name, logo, contact and WhatsApp
   number, delivery charges, bKash/Nagad numbers and account types, payment instructions. Then add categories and products.
8. **Backups** — add the cron line from the next section and copy the backup folder off the server.

**Update to a new version:** `git pull && docker compose -f docker-compose.prod.yml --env-file .env up -d --build`
(migrations run automatically). **Logs:** `docker compose -f docker-compose.prod.yml logs -f api`.

## Backup and restore

```sh
./scripts/backup.sh       # db-<time>.dump (pg_dump custom format) + storage-<time>.tar.gz in ./backups, keeps 14 days
crontab -e                # daily at 03:30:
30 3 * * * cd /opt/bdshop && ./scripts/backup.sh >> /var/log/bdshop-backup.log 2>&1
```

Copy `./backups` to another place every day (e.g. `rclone copy backups remote:bdshop-backups`). A backup on the same
disk does not protect you from a dead server.

**Restore** (replaces the current data; asks you to type `restore`):

```sh
./scripts/restore.sh backups/db-20261201T033000Z.dump backups/storage-20261201T033000Z.tar.gz
```

It stops Caddy, web and API, restores the database with `pg_restore --clean`, replaces the uploaded files (keeping the
API user as owner) and starts everything again. Restoring on a new server: do steps 1–5 of the deployment, copy the
backup files over, then run the restore script.

## How manual payment verification works (for the shop owner)

1. The customer places an order. The stock is reserved and the order waits for payment
   (default: 24 hours, change it in Settings → "Hours to pay").
2. The success page shows the **exact amount**, your **bKash/Nagad number** and what to use: **Send Money** for a
   personal number, **Payment** for a merchant number, **Cash Out** for an agent number.
3. The customer sends the money and enters the **TrxID** (from the bKash/Nagad SMS), the number they sent from, the
   amount, and optionally a screenshot. The order becomes **Payment submitted**. Nothing is verified automatically.
4. You open **Admin → Payments**. For each payment:
   - **Open your own bKash/Nagad app or statement and find this TrxID.** Check the amount and the sender number.
     Never trust the screenshot alone — screenshots can be edited.
   - If it matches: **Verify & confirm order**. If the amount is different (shown in red), tick the box only if you
     really received that amount.
   - If you cannot find it: **Reject** and write the reason (the customer sees it on the tracking page). The stock goes back.
5. Then move the order on: **Start processing → Mark as shipped → Mark as delivered**. The customer follows every
   step on their private tracking link.
6. Unpaid orders are cancelled automatically when the payment window ends, and their stock goes back.
   To cancel an order yourself, write a reason. If the customer already paid, refund them in bKash/Nagad yourself.

## Known limitations (out of MVP scope)

Product variants (size/color) · customer accounts · cash on delivery · coupons · refunds/returns flow · multiple
vendors · S3 storage (the storage interface exists, only the local disk driver is built) · admin 2FA · admin roles
(all admins have the same rights) · email/SMS notifications · product names/descriptions in two languages
(the interface is translated; product content is one field) · no automatic payment checking (by design).
