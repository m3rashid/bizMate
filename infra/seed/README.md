# seed

Deterministic dataset for the production-mode E2E stack in
`docker-compose.test.yml` and for local development (`make seed`). It applies
the goose migrations, bulk-loads Postgres and Mongo, and writes
`fixtures.json` for Playwright.

## Scale

`E2E_SEED_SCALE` multiplies a fixed base dataset (default `100`; CI-sized runs
use `500`):

| rows               | 1×  | 100×   | 500×    |
| ------------------ | --- | ------ | ------- |
| users              | 20  | 2,000  | 10,000  |
| workspaces         | 5   | 500    | 2,500   |
| projects           | 5   | 500    | 2,500   |
| tasks              | 15  | 1,500  | 7,500   |
| workflows          | 4   | 400    | 2,000   |
| forms              | 30  | 3,000  | 15,000  |
| form responses     | 500 | 50,000 | 250,000 |
| calendar events    | 50  | 5,000  | 25,000  |
| activity logs      | 100 | 10,000 | 50,000  |

IDs, emails and generated content are derived from `E2E_SEED` (default
`20261208`), so two runs produce the same dataset. Timestamps are relative to
the run time (calendar events around today, logs within the retention window),
and invite/reset JWTs are necessarily time-bound.

## Environment

| variable              | default          | meaning                                   |
| --------------------- | ---------------- | ----------------------------------------- |
| `POSTGRES_URI`        | app default      | Postgres connection                       |
| `MONGO_URI`           | app default      | Mongo connection                          |
| `MONGO_DATABASE_NAME` | `bizmatedb`      | Mongo database                            |
| `SESSION_SECRET`      | required         | signs invite/reset fixture tokens         |
| `SEED_DEFAULT_PASSWORD` | `password123`  | password of every seeded account          |
| `E2E_SEED_SCALE`      | `100`            | dataset multiplier                        |
| `E2E_SEED`            | `20261208`       | deterministic generator seed              |
| `E2E_MIGRATIONS_DIR`  | `db/migrations`  | goose migrations                          |
| `E2E_FIXTURES_PATH`   | `fixtures.json`  | where to write the fixture file           |
| `E2E_SEED_READY_FILE` | unset            | touched after a successful seed           |
| `FRONTEND_URL`        | app default      | used by the app env, not by the fixtures   |

The seeder expects an empty database (fresh compose volumes). It does not
truncate existing data, so reset the stack between runs:

```sh
docker compose -f docker-compose.test.yml down -v
```

## fixtures.json

Written to the `fixtures_data` volume, mounted read-only at `/fixtures` in the
Playwright container (`E2E_FIXTURES_PATH=/fixtures/fixtures.json`).

```json
{
  "version": 1,
  "scale": 100,
  "seed": 20261208,
  "password": "password123",
  "fillerEmailPattern": "e2e-user-%04d@bizmate.test",
  "fillerUsers": 1995,
  "workspace": { "id": "…", "name": "E2E Workspace 0001" },
  "users": {
    "owner":   { "id": "…", "name": "E2E Owner", "email": "e2e-owner@bizmate.test", "password": "password123", "role": "owner" },
    "admin":   { "…": "…", "role": "admin" },
    "member":  { "…": "…", "role": "member" },
    "viewer":  { "…": "…", "role": "viewer" },
    "invitee": { "…": "…", "role": "none" }
  },
  "invites": [
    { "target": "existingUser", "id": "…", "workspaceId": "…", "email": "e2e-invitee@bizmate.test", "token": "…", "acceptPath": "/app?inviteToken=…" },
    { "target": "newUser", "id": "…", "workspaceId": "…", "email": "e2e-new-invitee@bizmate.test", "token": "…", "acceptPath": "/app?inviteToken=…" }
  ],
  "passwordReset": { "userId": "…", "email": "e2e-member@bizmate.test", "token": "…", "resetPath": "/auth/reset-password?token=…" },
  "sampleFormId": "…",
  "sampleCalendarEventId": "…",
  "counts": { "users": 2000, "workspaces": 500, "projects": 500, "tasks": 1500, "workflows": 400, "forms": 3000, "formResponses": 50000, "calendarEvents": 5000, "activityLogs": 10000 }
}
```

Workflows are attached to real seeded forms. In workspace #1 they are
seeded disabled: E2E specs dispatch task, calendar and invite triggers there
constantly, and an enabled workflow would run mid-suite. No workflow runs are
seeded; real usage (submitting a response or "Run now") creates genuine runs.

Every seeded account logs in with `password`, including the filler users
(`e2e-user-0001@bizmate.test` …): each filler belongs to one workspace, so log
in as one to browse workspaces beyond #1. Workspace #1 is owned by
`owner`; `admin`, `member` and `viewer` are members with their named roles.
`invitee` is not a member yet and has a pending invite, as does the
not-yet-registered `newUser` target.

## Running

Inside the stack it runs before the backend:

```sh
docker compose -f docker-compose.test.yml up --build --exit-code-from playwright
```

For a bigger dataset:

```sh
E2E_SEED_SCALE=500 docker compose -f docker-compose.test.yml up --build --exit-code-from playwright
```

Against local dev services (`docker compose up -d`), `make seed` runs it with
dev-sized defaults, or run it directly:

```sh
go run ./infra/seed
```
