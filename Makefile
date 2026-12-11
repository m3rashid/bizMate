-include $(PWD)/.env.local

# E2E stack (docker-compose.test.yml); artifacts and fixtures as in CONTRIBUTING.md
E2E_COMPOSE := docker compose -f docker-compose.test.yml
E2E_PORTS := /tmp/bizmate-e2e-ports.yml
E2E_FIXTURES := /tmp/bizmate-e2e-fixtures.json
E2E_HOST := bizmate.test
E2E_ARGS ?=

.PHONY: up down gen new-migration migrate-up migrate-down clean build \
	e2e e2e-up e2e-hosts e2e-browsers e2e-ui e2e-headed e2e-stop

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

clean:
	docker compose down && sudo rm -rf .data tmp bin && sqlc generate

build:
	(rm -rf bin/backend || true) && go build -o bin/backend .

# Full E2E suite in Docker (headless); the stack is torn down afterwards.
# Seed knobs pass through the environment, e.g. E2E_SEED_SCALE=500 make e2e
e2e:
	$(E2E_COMPOSE) up --build --exit-code-from playwright; status=$$?; $(E2E_COMPOSE) down -v; exit $$status

# Start the E2E stack with Caddy exposed on :443 and copy the seed fixtures out.
e2e-up:
	@printf 'services:\n  caddy:\n    ports:\n      - "443:443"\n' > $(E2E_PORTS)
	$(E2E_COMPOSE) -f $(E2E_PORTS) up --build -d postgres mongo localstack seed backend caddy frontend
	$(E2E_COMPOSE) cp seed:/fixtures/fixtures.json $(E2E_FIXTURES)

# Resolve bizmate.test to localhost (needs sudo; removed by e2e-stop).
e2e-hosts:
	@grep -q '$(E2E_HOST)' /etc/hosts || echo '127.0.0.1 $(E2E_HOST)' | sudo tee -a /etc/hosts

# Install the browser revision matching the installed Playwright (once).
e2e-browsers:
	cd web && pnpm exec playwright install chromium

# Watch the suite in Playwright UI mode against the Docker stack.
# Narrow it down with: make e2e-ui E2E_ARGS="e2e/smoke.spec.ts"
e2e-ui: e2e-up e2e-hosts e2e-browsers
	cd web && E2E_FIXTURES_PATH=$(E2E_FIXTURES) pnpm exec playwright test --ui --project=chromium $(E2E_ARGS)

# Same, with visible browser windows.
e2e-headed: e2e-up e2e-hosts e2e-browsers
	cd web && E2E_FIXTURES_PATH=$(E2E_FIXTURES) pnpm exec playwright test --headed --project=chromium $(E2E_ARGS)

# Tear down the E2E stack and remove the hosts entry.
e2e-stop:
	-$(E2E_COMPOSE) down -v
	-@sudo sed -i.bak '/127.0.0.1 $(E2E_HOST)/d' /etc/hosts && sudo rm -f /etc/hosts.bak
	-rm -f $(E2E_PORTS) $(E2E_FIXTURES)
