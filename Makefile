-include $(PWD)/cmd/api/.env.local

# E2E stack (docker-compose.test.yml); artifacts and fixtures as in CONTRIBUTING.md
E2E_COMPOSE := docker compose -f docker-compose.test.yml
E2E_PORTS := /tmp/bizmate-e2e-ports.yml
E2E_FIXTURES := /tmp/bizmate-e2e-fixtures.json
E2E_HOST := bizmate.test
# Host-run Playwright reads SES mail through the published LocalStack port.
E2E_MAILBOX_URL ?= http://localhost:4566/_aws/ses
E2E_ARGS ?=
# Local-dev seed size (rows are multiplied by this; 1 ≈ 20 users, 5 workspaces)
SEED_SCALE ?= 1

.PHONY: up start status gen new-migration migrate-up migrate-down build seed \
	e2e e2e-stack e2e-ui e2e-headed e2e-stop clean

up:
	@docker compose up -d --wait

# Snapshot of both compose stacks: services, health, resources and volumes.
status:
	@printf '\n\033[1mDev stack\033[0m\n'
	@docker compose ps --all --format 'table {{.Service}}\t{{.Status}}\t{{.Ports}}'
	@printf '\n\033[1mE2E stack\033[0m\n'
	@$(E2E_COMPOSE) ps --all --format 'table {{.Service}}\t{{.Status}}\t{{.Ports}}'
	@printf '\n\033[1mResources\033[0m\n'
	@ids="$$(docker compose ps -q; $(E2E_COMPOSE) ps -q)"; \
	if [ -n "$$ids" ]; then \
		docker stats --no-stream --format 'table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}' $$ids; \
	else \
		echo "no running containers (start a stack: make up or make e2e-stack)"; \
	fi
	@printf '\n\033[1mVolumes\033[0m\n'
	@docker volume ls --filter name=bizmate --format 'table {{.Name}}\t{{.Driver}}'

gen:
	@sqlc generate

# Regenerates the TypeScript mirror of bizMate/contracts (tygo.yaml).
types:
	@go run github.com/gzuidhof/tygo@v0.2.21 generate; cd web && pnpm lint && pnpm format:fix; cd ..

new-migration:
	@goose -dir db/migrations create $(name) sql

migrate-up:
	@goose -dir db/migrations postgres $(POSTGRES_URI) up

migrate-down:
	@goose -dir db/migrations postgres $(POSTGRES_URI) down

# Local-dev seed against `make up`; bigger dataset: SEED_SCALE=5 make seed
seed:
	E2E_SEED_SCALE=$(SEED_SCALE) E2E_FIXTURES_PATH=tmp/fixtures.json go run ./infra/seed

clean:
	@docker stop $$(docker ps -aq) 2>/dev/null || true
	@docker rm $$(docker ps -aq) 2>/dev/null || true
	@docker volume rm $$(docker volume ls -q) 2>/dev/null || true
	@rm -rf .data tmp bin/backend bin/worker
	@sqlc generate

build:
	@(rm -rf bin/backend || true) && go build -o bin/backend ./cmd/api

build-worker:
	@go build -o bin/worker ./cmd/workflow-worker

build-thumbnail-worker:
	@go build -o bin/thumbnail-worker ./cmd/thumbnail-worker

# Full E2E suite in Docker
# Seed knobs pass through the environment, e.g. E2E_SEED_SCALE=500 make e2e
e2e:
	@trap '$(E2E_COMPOSE) down -v' EXIT; \
	$(E2E_COMPOSE) up --build -d && { $(E2E_COMPOSE) logs -f playwright; $(E2E_COMPOSE) wait playwright >/dev/null; }

# Daily dev: containers with hot reload (air), migrations, then Next dev (HMR).
# Also serves the SES mailbox UI on :7777 (allowed by EXTRA_CORS_ALLOWED_ORIGINS).
start: up migrate-up
	@python3 -m http.server 7777 --directory infra/mailbox >/dev/null 2>&1 & echo "Mailbox UI: http://localhost:7777"
	@cd web && pnpm dev

# Full app stack in Docker (no Playwright), with Caddy/LocalStack published.
e2e-stack:
	@grep -q '$(E2E_HOST)' /etc/hosts || { echo "$(E2E_HOST) is missing from /etc/hosts; add it first: echo '127.0.0.1 $(E2E_HOST)' | sudo tee -a /etc/hosts"; exit 1; }
	@printf 'services:\n  caddy:\n    ports:\n      - "443:443"\n  localstack:\n    ports:\n      - "4566:4566"\n' > $(E2E_PORTS)
	@$(E2E_COMPOSE) -f $(E2E_PORTS) up --build -d postgres mongo localstack seed backend caddy frontend
	@$(E2E_COMPOSE) cp seed:/fixtures/fixtures.json $(E2E_FIXTURES)
	@cd web && pnpm exec playwright install chromium

# Watch the suite in Playwright UI mode; interactive test runs
# Narrow it down with: make e2e-ui E2E_ARGS="e2e/smoke.spec.ts"
e2e-ui: e2e-stack
	@cd web && E2E_MAILBOX_URL=$(E2E_MAILBOX_URL) E2E_FIXTURES_PATH=$(E2E_FIXTURES) pnpm exec playwright test --ui --project=chromium $(E2E_ARGS)

# Same as e2e-ui, with visible browser windows and non-interactive test-runs.
e2e-headed: e2e-stack
	@cd web && E2E_MAILBOX_URL=$(E2E_MAILBOX_URL) E2E_FIXTURES_PATH=$(E2E_FIXTURES) pnpm exec playwright test --headed --project=chromium $(E2E_ARGS)

# Tear down the E2E stack.
e2e-stop:
	@-$(E2E_COMPOSE) down -v
	@-rm -f $(E2E_PORTS) $(E2E_FIXTURES)
