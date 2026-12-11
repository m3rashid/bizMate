-include $(PWD)/.env.local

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

.PHONY: up down gen new-migration migrate-up migrate-down clean build seed \
	e2e e2e-stack e2e-ui e2e-headed e2e-stop

up:
	docker compose up -d

down:
	docker compose down

gen:
	sqlc generate

new-migration:
	goose -dir db/migrations create $(name) sql

migrate-up:
	goose -dir db/migrations postgres $(POSTGRES_URI) up

migrate-down:
	goose -dir db/migrations postgres $(POSTGRES_URI) down

# Local-dev seed against `make up`; bigger dataset: SEED_SCALE=5 make seed
seed:
	E2E_SEED_SCALE=$(SEED_SCALE) E2E_FIXTURES_PATH=tmp/fixtures.json go run ./infra/seed

clean:
	docker compose down && sudo rm -rf .data tmp bin && sqlc generate

build:
	(rm -rf bin/backend || true) && go build -o bin/backend .

# Full E2E suite in Docker (headless)
# Seed knobs pass through the environment, e.g. E2E_SEED_SCALE=500 make e2e
e2e:
	$(E2E_COMPOSE) up --build --exit-code-from playwright; status=$$?; $(E2E_COMPOSE) down -v; exit $$status

e2e-stack:
	@grep -q '$(E2E_HOST)' /etc/hosts || { echo "$(E2E_HOST) is missing from /etc/hosts; add it first: echo '127.0.0.1 $(E2E_HOST)' | sudo tee -a /etc/hosts"; exit 1; }
	@printf 'services:\n  caddy:\n    ports:\n      - "443:443"\n  localstack:\n    ports:\n      - "4566:4566"\n' > $(E2E_PORTS)
	$(E2E_COMPOSE) -f $(E2E_PORTS) up --build -d postgres mongo localstack seed backend caddy frontend
	$(E2E_COMPOSE) cp seed:/fixtures/fixtures.json $(E2E_FIXTURES)
	cd web && pnpm exec playwright install chromium

# Watch the suite in Playwright UI mode; interactive test runs
# Narrow it down with: make e2e-ui E2E_ARGS="e2e/smoke.spec.ts"
e2e-ui: e2e-stack
	cd web && E2E_MAILBOX_URL=$(E2E_MAILBOX_URL) E2E_FIXTURES_PATH=$(E2E_FIXTURES) pnpm exec playwright test --ui --project=chromium $(E2E_ARGS)

# Same as e2e-ui, with visible browser windows and non-interactive test-runs.
e2e-headed: e2e-stack
	cd web && E2E_MAILBOX_URL=$(E2E_MAILBOX_URL) E2E_FIXTURES_PATH=$(E2E_FIXTURES) pnpm exec playwright test --headed --project=chromium $(E2E_ARGS)

# Tear down the E2E stack.
e2e-stop:
	-$(E2E_COMPOSE) down -v
	-rm -f $(E2E_PORTS) $(E2E_FIXTURES)
