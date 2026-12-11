# Contributing

Thanks for considering a contribution!

## Getting started

1. Fork, then clone the repo and follow the [installation steps in the README](README.md#installation).
2. `make up` starts the databases and API; `make migrate-up` applies migrations. `make seed` loads a small demo dataset (log in as `e2e-owner@bizmate.test` with `SEED_DEFAULT_PASSWORD`, `password123` by default); run `docker compose down -v` before re-seeding.
3. The backend is Go + Fiber at the repo root, the frontend is Next.js in `web/`.

## End-to-end tests

The full app also runs as a production-like stack in Docker: Caddy with TLS, Postgres,
Mongo, LocalStack SES, a seeded database, and Playwright across chromium, firefox and
webkit. No host ports are published.

```bash
docker compose -f docker-compose.test.yml up --build --exit-code-from playwright
# when the run ends, remove the containers and volumes:
docker compose -f docker-compose.test.yml down -v
```

The host-side watch modes (`make e2e-ui`, `make e2e-headed`) need `bizmate.test` to
resolve to localhost. It is a reserved TLD with no public DNS, so map it in
`/etc/hosts` once (root-owned, hence sudo; the entry is left in place):

```bash
echo '127.0.0.1 bizmate.test' | sudo tee -a /etc/hosts
```

`E2E_SEED_SCALE` controls how much data is seeded (default `100`; CI uses `500`), and
`E2E_SEED` fixes the seed for reproducible runs. Failures leave traces, videos and
screenshots in `web/test-results/` (the HTML report goes to `web/playwright-report/`).
CI runs the same stack on every push to `main` (`.github/workflows/e2e.yml`).

## Ground rules

- **Every commit must pass CI:** backend `go build/vet/test`, frontend `lint/test/build`.
- **SQL changes:** edit `db/query/*.sql`, then run `sqlc generate` (or `make gen`) and commit the regenerated files together with the query.
- **New migrations:** `make new-migration name=your_change`, forward-only in spirit — write migrations so they can run against existing data.
- **Tenancy:** every query and handler must stay workspace-scoped. If you add a route that takes a workspace id, it belongs behind `CheckAuthMiddlewareWithWorkspace` (see `utils/auth.go`) plus a permission check where the object type has one.
- **Security fixes** follow [SECURITY.md](SECURITY.md) — no public issues for vulnerabilities.

## Pull requests

- One logical change per PR, with a conventional-commit style message (`feat:`, `fix:`, `chore:`, ...).
- New non-trivial logic ships with a test.
- By submitting a PR you agree your contribution is licensed under the
  repository's [Apache-2.0 license](LICENSE).
