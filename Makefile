# BD Shop — developer commands. Recipes use POSIX sh (Linux, macOS, Git Bash on Windows).
SHELL := /bin/sh

COMPOSE      ?= docker compose
COMPOSE_PROD ?= docker compose -f docker-compose.prod.yml --env-file .env
TEST_DATABASE_URL ?= postgres://bdshop:bdshop@localhost:5433/bdshop_test?sslmode=disable
export TEST_DATABASE_URL
# Stop Git Bash (MSYS) on Windows from rewriting container paths like /app/admin.
export MSYS_NO_PATHCONV := 1

.PHONY: help dev up down logs ps db migrate-up migrate-down migrate-status create-admin seed \
        test test-api test-web e2e lint build clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

dev: ## Build and start postgres, api and web (foreground)
	$(COMPOSE) up --build

up: ## Build and start the dev stack in the background
	$(COMPOSE) up --build -d

down: ## Stop the dev stack (keeps data volumes)
	$(COMPOSE) down

logs: ## Follow logs of all services
	$(COMPOSE) logs -f

ps: ## Show service status
	$(COMPOSE) ps

db: ## Start only postgres (for Go tests / running the API on the host)
	$(COMPOSE) up -d --wait postgres

migrate-up: ## Apply pending migrations
	$(COMPOSE) run --rm --no-deps --entrypoint /app/admin api migrate up

migrate-down: ## Roll back the last migration
	$(COMPOSE) run --rm --no-deps --entrypoint /app/admin api migrate down

migrate-status: ## Show migration status
	$(COMPOSE) run --rm --no-deps --entrypoint /app/admin api migrate status

create-admin: ## Create an admin: make create-admin EMAIL=a@b.com USERNAME=owner NAME="Full Name"
	@test -n "$(EMAIL)" && test -n "$(USERNAME)" && test -n "$(NAME)" || \
		{ echo 'usage: make create-admin EMAIL=you@example.com USERNAME=owner NAME="Your Name"'; exit 2; }
	$(COMPOSE) exec api /app/admin create-admin --email "$(EMAIL)" --username "$(USERNAME)" --name "$(NAME)"

seed: ## Load demo categories, products and settings (dev only, empty catalog)
	$(COMPOSE) exec api /app/admin seed

test: test-api test-web ## Go tests + web unit tests

test-api: db ## Go tests against the dev postgres (TEST_DATABASE_URL)
	cd services/api && go test -count=1 ./...

test-web: ## Vitest unit tests
	cd apps/web && npm test

e2e: ## Playwright end-to-end tests (needs the stack running: make up)
	cd apps/web && npx playwright test

lint: ## go vet (+ golangci-lint if installed), eslint, tsc
	cd services/api && go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then cd services/api && golangci-lint run ./...; else echo "golangci-lint not installed, skipped"; fi
	cd apps/web && npx eslint . && npx tsc --noEmit

build: ## Build Go binaries and the web app locally
	cd services/api && go build -o bin/ ./cmd/...
	cd apps/web && npm run build

clean: ## Stop the stack and DELETE its volumes (database + uploads)
	$(COMPOSE) down -v
