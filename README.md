### BizMate

<a href="https://www.producthunt.com/posts/bizmate-2?embed=true&utm_source=badge-featured&utm_medium=badge&utm_souce=badge-bizmate&#0045;2" target="_blank"><img src="https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=491314&theme=light" alt="Bizmate - Streamline&#0032;your&#0032;organization&#0032;workflow | Product Hunt" style="width: 250px; height: 54px;" width="250" height="54" /></a>

BizMate is an open-source business management system that aims to streamline the process of managing businesses with the following key features

- **Independent Workspaces**: Manage multiple business environments with separate workspaces.
- **User Management**: Invite users, assign roles, and set permissions within each workspace.
- **Role-Based Access Control**: Fully customizable roles and permission settings for enhanced security.
- **Forms Management**: Includes a drag-and-drop builder for creating forms, along with analytics and insights for better data management.
- **Calendar**: Schedule events across month, week, and day views, shared within your workspace (recurrence rules are on the roadmap).

<img src="./web/screenshots/1.png" />
<img src="./web/screenshots/2.png" />
<img src="./web/screenshots/3.png" />

#### Tech Stack

- **Frontend**: TypeScript, TanStack Start/Router, React, HeadlessUI, Tailwindcss
- **Backend**: Golang, net/http, AWS
- **Database**: PostgreSQL, SQLC (query-parser and codegen), Goose (database migrations), MongoDB (activity logs and form drafts), Redis (shared rate limits and throttles when scaled)
- **Others**: Docker, Docker compose, Makefile, Shell, Caddy server, Air (hot-reload)

#### Installation

To get started with BizMate, follow these steps:

**Prerequisites**

- Docker & Docker Compose installed on your machine
- Go 1.27+ (for migrations and running the backend outside Docker; the exact toolchain is pinned in `go.mod`)
- Node.js 26+ and pnpm (for the frontend)
- Goose (for database migrations)

**Steps**

1. Clone the repository:

```bash
git clone https://github.com/m3rashid/bizMate.git
```

2. Navigate to the project directory (repo root — the Go backend lives at the root, the TanStack Start app in `web/`):

```bash
cd bizMate
```

3. Configuration

```bash
# Every binary loads its own env file from its cmd directory. Copy the sample
# for each one you run, e.g.:
cp cmd/api/.env.sample cmd/api/.env.local
cp cmd/workflow-worker/.env.sample cmd/workflow-worker/.env.local
cp cmd/thumbnail-worker/.env.sample cmd/thumbnail-worker/.env.local
cp cmd/agent-worker/.env.sample cmd/agent-worker/.env.local
# then set SESSION_SECRET and TWO_FACTOR_ENCRYPTION_KEY in cmd/api/.env.local,
# each e.g.: openssl rand -base64 32
# TWO_FACTOR_ENCRYPTION_KEY encrypts 2FA secrets and signs 2FA challenges,
# trusted devices and passkey ceremonies. Keep it separate from SESSION_SECRET
# so rotating the session key cannot lock 2FA users out.
# and set MAILER_EMAIL to a verified SES sender: signup verification and
# password recovery emails need it, and registration is refused without it
# In deployment you can export the variables in the shell instead; exported
# values win over the files.
```

4. Setup tools

```bash
go install github.com/pressly/goose/v3/cmd/goose@latest # install goose for migrations
# or if you have a mac, you can do `brew install goose`

go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest # install sqlc for query-building (only needed if you change db/query/*.sql)
```

5. Start the databases and the API (hot-reload) using Docker Compose:

```bash
docker compose up -d
```

6. Run the database migrations:

```bash
make migrate-up
```

7. Seed a small demo dataset (optional; the stack from step 5 must be up):

```bash
make seed
```

Every seeded account logs in with `SEED_DEFAULT_PASSWORD` (`password123` by default), e.g. `e2e-owner@bizmate.test`. Re-seeding needs an empty database, so run `docker compose down -v` first.

8. Start the frontend:

```bash
cd web
pnpm install
cp .env.example .env.local
pnpm dev
```

9. Open http://localhost:3000 and register a user at `/auth/register` (backend API runs on http://localhost:4000).

#### Deployment

The production image (`prod.Dockerfile`) builds a static backend binary, runs it as a non-root user, and exposes a liveness endpoint at `GET /health`.

```bash
# 1. Build the image
docker build -f prod.Dockerfile -t bizmate-api .

# 2. Point the env at your production databases and secrets (see cmd/api/.env.sample for every variable;
#    SERVER_MODE=production tightens errors and cookie security; FRONTEND_URL sets the allowed origin
docker run -d --name bizmate-api \
  -p 4000:4000 \
  --env-file .env.production \
  bizmate-api

# 3. Apply migrations against the production database (goose is host-side)
make migrate-up

# 4. Verify health
curl -fs http://localhost:4000/health
```

The API speaks plain HTTP — put TLS in front with a reverse proxy (Caddy/Nginx) and set `COOKIE_DOMAIN`, `FRONTEND_URL`, and `AUTH_CLIENT_CALLBACK` to your real hosts. `FRONTEND_URL` is the exact browser origin allowed by credentialed CORS and cookie-write CSRF checks. Set `TRUSTED_PROXIES` to the API process's actual proxy IPs so rate limiting can safely use the client IP; do not trust arbitrary forwarded headers. When running more than one API instance, set `REDIS_URL` so rate limits and login/email throttles are shared; without it that state is per-process. The frontend builds to static files (`cd web && pnpm build`, output in `web/dist/client`) and points at the API via `VITE_BACKEND_API` at build time; it needs no server runtime. Rollbacks are the previous image tag plus `make migrate-down` if a migration must be reverted (every migration ships a tested down path).

Thumbnails run as a second process from the same image (`/app/thumbnail-worker`, unit in `infra/bizmathumbnailworker.service`). It needs `THUMBNAIL_QUEUE_ENABLED=true`, `THUMBNAIL_JOBS_QUEUE_URL`, and the bucket configured to send `s3:ObjectCreated:*` events for the `workspaces/` prefix to that SQS queue (the queue needs a policy allowing S3 to send to it). Generated previews are stored under the `thumbnails/` prefix, so they never re-trigger the worker. `ffmpeg` and `poppler-utils` are baked into the image for video and PDF previews.

Backups are standard tooling, verified as a dump/restore roundtrip:

```bash
# postgres (system of record)
docker compose exec -T postgresdb pg_dump -U genos --no-owner bizmatedb > backup.sql
# mongo (activity logs and form drafts)
docker compose exec -T mongodb mongodump -u genos -p genos --authenticationDatabase admin --archive > backup.mongo.archive
```

Restore with `psql -U genos <databasename> < backup.sql` / `mongorestore --archive < backup.mongo.archive`.

#### Two-factor authentication recovery

When a user loses their authenticator app, they can still get in, in this order:

1. **Recovery code** at the login challenge. Codes are one-time and the remaining count is shown on the account page. After signing in, regenerate them there (it asks for the password or another factor) and download the new set.
2. **Email one-time code**, requested from the login challenge ("Email me a code instead"). It needs `MAILER_EMAIL` configured, expires in 10 minutes and works once.
3. **A registered passkey** ("Use a passkey instead" / "Sign in with a passkey"), when passkeys are enabled.

If all factors are lost, an administrator must disable 2FA for that user directly in the database (`update users set two_factor_enabled = false, two_factor_secret = null where email = '...'`) after verifying the person's identity out of band, then the user can log in and re-enable it. The same statement is the recovery path if `TWO_FACTOR_ENCRYPTION_KEY` is ever lost: secrets become unreadable, so every 2FA user needs to re-enroll.

Rotating `SESSION_SECRET` is safe: 2FA secrets and pending challenges use `TWO_FACTOR_ENCRYPTION_KEY`. Rotating `TWO_FACTOR_ENCRYPTION_KEY` invalidates every 2FA secret, trusted device and pending passkey ceremony, so plan it as a forced re-enrollment.

#### Agents and MCP

BizMate has a built-in workspace agent and exposes an MCP server, so external agent clients (Claude, Cursor, scripts) can connect through OAuth.

Configuration (see `cmd/api/.env.sample` and `cmd/agent-worker/.env.sample` for the full list):

- `AGENTS_ENABLED` - global kill switch (default `true`; each workspace must still enable agents).
- `AGENT_MODEL_PROVIDER` (`openai_compatible` or `anthropic`), `AGENT_MODEL`, `AGENT_API_KEY`, and for gateways `AGENT_BASE_URL`.
- `AGENT_QUEUE_ENABLED`, `AGENT_JOBS_QUEUE_URL`, `AGENT_WORKER_CONCURRENCY` - run `cmd/agent-worker` for durable execution; without a queue the API executes runs inline.
- `MCP_BASE_URL` and `OAUTH_SERVER_ISSUER_URL` - the public MCP endpoint and OAuth issuer advertised in metadata.
- `AGENT_RATE_LIMIT_PER_MINUTE` / `AGENT_RATE_LIMIT_BURST` - one bucket per user per workspace.
- `RETENTION_ENABLED` - run the retention worker in `cmd/agent-worker`.

Workspace admins enable agents in **Admin → Agents**, where they also set the credit pool, the external connections policy and the allowed OAuth clients. Members then connect a client through the consent screen (`/oauth/authorize`); each connection is one external agent principal that can be revoked from the Connections page. Tokens are short-lived, refresh tokens rotate, and every action is attributed in the activity log.

#### Contributions

Feel free to open issues or pull requests — see [CONTRIBUTING.md](CONTRIBUTING.md) for setup and ground rules, and [SECURITY.md](SECURITY.md) for reporting vulnerabilities.

#### License

Released under the [Apache-2.0 license](LICENSE).
