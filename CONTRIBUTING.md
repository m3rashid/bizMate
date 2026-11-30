# Contributing

Thanks for considering a contribution!

## Getting started

1. Fork, then clone the repo and follow the [installation steps in the README](README.md#installation).
2. `make up` starts the databases and API; `make migrate-up` applies migrations.
3. The backend is Go + Fiber at the repo root, the frontend is Next.js in `web/`.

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
