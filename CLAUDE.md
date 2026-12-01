# BD Shop — instructions for Claude Code

Single-business, multi-category e-commerce web app for Bangladesh.
Customers browse, add to cart, check out as guests and pay **manually** with bKash or Nagad.
The admin verifies each payment by hand in their own bKash/Nagad account. No payment gateway, no WhatsApp Business API.

The full design is in `docs/PLAN.md`. The database schema is fixed in `services/api/migrations/00001_init.sql`
(already tested on PostgreSQL 16). Progress is tracked in `docs/PROGRESS.md`.

**Read `docs/PLAN.md` and `docs/PROGRESS.md` at the start of every session before writing code.**

## Language

- All code, identifiers, API routes, DB names, comments, commit messages: **English**.
- When explaining to the user in chat: simple English, short sentences, concrete examples. The user may write in Banglish; that is fine.

## Stack

- Backend: Go, `go-chi/chi/v5`, `jackc/pgx/v5` (`pgxpool`), `log/slog`, `pressly/goose/v3` (embedded SQL migrations),
  `go-playground/validator/v10`, `golang.org/x/crypto/argon2`, `go-chi/httprate`, `go-chi/cors` (dev only).
- Frontend: Next.js (App Router) + React + TypeScript, Tailwind CSS, shadcn/ui, lucide-react, React Hook Form, Zod, Zustand, next-intl.
- Database: PostgreSQL.
- Infra: Docker, Docker Compose, Caddy (production reverse proxy).
- Tests: Go `testing` against a real Postgres test database; Vitest + Testing Library; Playwright for E2E.

### Versions

Before adding any dependency, check the current stable version yourself
(`go list -m -versions <module>`, `npm view <pkg> version`, official docs). Pin exact versions.
Never invent package APIs. If you are unsure how a current API works (for example Next.js file
conventions, which change between major versions), read the installed package's docs/types first.

## Golden rules (never break these)

1. **Never trust the frontend for money.** The backend reads prices from the DB and computes every total.
2. **Money is integer paisa** (`BIGINT` in SQL, `int64` in Go, `number` integer in TS). No floats anywhere in money math.
   Format to taka only at display time.
3. **A payment is never verified automatically.** Submitting a TrxID or screenshot only creates a `PENDING_VERIFICATION` payment.
4. **Stock**: decrement inside the order-creation transaction with `SELECT ... FOR UPDATE` (rows locked in ascending id order).
   Restore stock **exactly once** using the `orders.stock_released_at` guard + `inventory_movements_order_once` unique index.
5. **Status changes are conditional**: `UPDATE ... WHERE id = $1 AND status = $expected`. Zero rows → `409`.
6. Only parameterized SQL. Sort columns come from a whitelist map.
7. Never store plain passwords or secrets in code. Secrets (`DATABASE_URL`, `CSRF_SECRET`) come from env vars; production refuses to start without them.
8. Never expose in public responses: full customer phone, admin notes, internal IDs, IPs, payment screenshots.
9. Do not change the schema, endpoint paths, status names or folder structure silently.
   If a change is truly needed: add a **new** migration file (never edit `00001_init.sql` after it is applied),
   update `docs/PLAN.md`, and log the decision in `docs/PROGRESS.md` under "Decisions".
10. **Never claim tests pass unless you ran them in this session and saw them pass.** Paste the real command output summary.
11. No "TODO: implement later" for core functionality. If something is out of MVP scope, it is listed in PLAN.md "Out of MVP scope".

## Project layout (summary — full tree in PLAN.md)

```
apps/web/            Next.js app
services/api/        Go module (cmd/, internal/, migrations/, tests/)
infra/caddy/         Caddyfile
docs/                PLAN.md, PROGRESS.md
docker-compose.yml   dev stack (postgres, api, web)
```

Go code is organized by **feature module** (`internal/catalog`, `internal/order`, `internal/payment`, ...), each with
`handler.go` → `service.go` → `repository.go` (+ `model.go`). Shared code lives in `internal/platform/*`.
Dependency direction is one way: handler → service → repository. Repositories accept a `DBTX` interface
so a service can run several modules' queries in one `pgx.Tx`.

## Commands (keep this section accurate as the project grows)

```
make dev            # docker compose up (postgres, api, web)
make migrate-up     # apply migrations
make test           # Go tests + web unit tests
make test-api       # Go tests only (needs TEST_DATABASE_URL)
make test-web       # Vitest
make e2e            # Playwright
make lint           # go vet + golangci-lint (if installed) + eslint + tsc --noEmit
```

## How to work on a phase

1. Read PLAN.md + PROGRESS.md. Restate the phase goal and the files you will touch in 5–10 lines.
2. Implement in small steps. Build and run as you go (`go build ./...`, `go test ./...`, `npm run build`, `npx tsc --noEmit`).
3. Write the tests listed for the phase. Run them. Fix until green.
4. Manually verify with real requests (curl examples) or by running the app.
5. Update `docs/PROGRESS.md`: tick finished items, list endpoints/pages added, record decisions and known issues.
6. Update README "How to run" if commands changed.
7. Commit with a clear message (`feat(phase-3): admin auth and catalog APIs`). One phase = one or more focused commits.
8. End with a short report: what was built, how to run it, how to test it, what is left.

## Definition of done (every phase)

- `go build ./...` and `go vet ./...` clean; `npm run build` and `npx tsc --noEmit` clean (for phases that touch the web app).
- Phase tests written **and run** — green.
- No secrets committed. `.env.example` updated for any new variable.
- PROGRESS.md updated.
