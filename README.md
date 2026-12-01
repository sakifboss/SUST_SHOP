# BD Shop (SUST_SHOP)

Single-business, multi-category e-commerce web app for Bangladesh. Customers browse, add to cart,
check out as guests and pay **manually** with bKash or Nagad; the shop owner verifies each payment by hand.

- Design: [docs/PLAN.md](docs/PLAN.md) · Progress: [docs/PROGRESS.md](docs/PROGRESS.md)
- Backend: Go (chi, pgx, goose) in `services/api` · Frontend: Next.js + Tailwind + shadcn/ui in `apps/web` · PostgreSQL

## How to run (development)

### Requirements

| Tool | Version | Notes |
| --- | --- | --- |
| Docker Desktop | 29+ | must be running |
| Go | 1.26+ | for running Go tests / the API on the host |
| Node.js | 24 LTS recommended (20.19+ works) | for the web app on the host |
| make | any | Windows: `winget install ezwinports.make`, then use Git Bash |

### 1. Start everything

```sh
cp .env.example .env        # optional: the defaults work for local development
make dev                    # = docker compose up --build  (postgres, api, web)
```

- Web: http://localhost:3000
- API health: http://localhost:8080/api/v1/health → `{"data":{"status":"ok"}}`
- Postgres: `localhost:5433` (user/pass/db `bdshop`). Port 5433 avoids a clash with a locally installed PostgreSQL.

The API container applies database migrations automatically on start (`api -migrate`).

### 2. Create the first admin

```sh
make create-admin EMAIL=owner@example.com USERNAME=owner NAME="Shop Owner"
# or: docker compose exec api /app/admin create-admin --email owner@example.com --username owner --name "Shop Owner"
```

You are asked for the password twice (not shown on screen, minimum 12 characters).
There is no default admin and no default password.

### 3. Demo data (optional, development only)

```sh
make seed     # = docker compose exec api /app/admin seed
```

Loads 9 categories (+ sub-categories), 30 products with placeholder images, and store settings
(bKash/Nagad numbers, delivery charges). It only runs on an empty catalog and refuses `APP_ENV=production`.
To start over: `make clean && make up && make seed` (this deletes the local database and uploads).

### 4. Hot-reload development (optional)

```sh
make db                                   # only postgres in Docker
cd services/api && go run ./cmd/api -migrate
cd apps/web && npm install && npm run dev # http://localhost:3000, /api/* is proxied to :8080
```

### Useful commands

```
make up / make down        start in background / stop (data is kept)
make logs                  follow logs
make migrate-up            apply migrations       (also: migrate-down, migrate-status)
make seed                  demo categories, products and settings (dev only)
make test                  Go tests + web unit tests
make test-api              Go tests only (starts postgres, uses TEST_DATABASE_URL)
make test-web              Vitest
make lint                  go vet, golangci-lint (if installed), eslint, tsc
make clean                 stop and DELETE the database and uploads volumes
```

Without `make` (plain PowerShell / any shell):

```sh
docker compose up --build -d
docker compose up -d --wait postgres
cd services/api; $env:TEST_DATABASE_URL="postgres://bdshop:bdshop@localhost:5433/bdshop_test?sslmode=disable"; go test ./...
cd apps/web; npm test
```

## API quick start (curl)

Admin requests need the session cookie, the `X-CSRF-Token` header (from login or `/auth/me`) and an allowed `Origin`.

```sh
API=http://localhost:8080/api/v1
# 1. login (stores the cookie in jar.txt, prints the csrf_token)
curl -c jar.txt -H 'Origin: http://localhost:3000' -H 'Content-Type: application/json' -d '{"login":"owner","password":"<your password>"}' $API/admin/auth/login
CSRF=<csrf_token from the response>
H="-b jar.txt -H Origin:http://localhost:3000 -H X-CSRF-Token:$CSRF"

# 2. create a category
curl $H -H 'Content-Type: application/json' -d '{"name":"Grocery"}' $API/admin/categories
# 3. create a product (prices are integer paisa: 450.00 taka = 45000)
curl $H -H 'Content-Type: application/json' -d '{"category_id":1,"name":"Miniket Rice 5kg","regular_price_paisa":45000,"sale_price_paisa":42000,"stock_quantity":25}' $API/admin/products
# 4. upload images (JPEG/PNG/WebP, max 5 MB each)
curl $H -F "images=@rice.jpg" $API/admin/products/1/images
# 5. list products (public)
curl "$API/products?q=rice&sort=price_asc&page=1&page_size=20"
```

## Tests

Go tests run against a real PostgreSQL. `TEST_DATABASE_URL` points at a maintenance database
(`bdshop_test`, created automatically by `infra/postgres/init`). Each test gets its own fresh database
cloned from a migrated template, so tests can commit and run concurrently without affecting each other.
