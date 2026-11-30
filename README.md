### BizMate

<a href="https://www.producthunt.com/posts/bizmate-2?embed=true&utm_source=badge-featured&utm_medium=badge&utm_souce=badge-bizmate&#0045;2" target="_blank"><img src="https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=491314&theme=light" alt="Bizmate - Streamline&#0032;your&#0032;organization&#0032;workflow | Product Hunt" style="width: 250px; height: 54px;" width="250" height="54" /></a>

BizMate is an open-source business management system that aims to streamline the process of managing businesses with the following key features

- **Independent Workspaces**: Manage multiple business environments with separate workspaces.
- **User Management**: Invite users, assign roles, and set permissions within each workspace.
- **Role-Based Access Control**: Fully customizable roles and permission settings for enhanced security.
- **Forms Management**: Includes a drag-and-drop builder for creating forms, along with analytics and insights for better data management.
- **Upcoming Features**: Currently working on adding a calendar feature to help with scheduling.

<img src="./screenshots/1.png" />
<img src="./screenshots/2.png" />
<img src="./screenshots/3.png" />

#### Tech Stack

- **Frontend**: TypeScript, NextJs, React, HeadlessUI, Tailwindcss
- **Backend**: Golang, GoFiber, AWS
- **Database**: PostgreSQL, SQLC (query-parser and codegen), Goose (database migrations), MongoDB (logs and responses)
- **Others**: Docker, Docker compose, Makefile, Shell, Caddy server, Air (hot-reload)

#### Installation

To get started with BizMate, follow these steps:

**Prerequisites**

- Docker & Docker Compose installed on your machine
- Go 1.24+ (for migrations and running the backend outside Docker)
- Node.js 18+ and pnpm (for the frontend)
- Goose (for database migrations)

**Steps**

1. Clone the repository:

```bash
git clone https://github.com/m3rashid/bizMate.git
```

2. Navigate to the project directory (repo root — the Go backend lives at the root, the Next.js app in `web/`):

```bash
cd bizMate
```

3. Configuration

```bash
# Copy the sample env file and generate a session secret for JWT signing
cp .env.sample .env.local
# then set SESSION_SECRET in .env.local, e.g. output of: openssl rand -base64 32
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

7. Start the frontend:

```bash
cd web
pnpm install
cp .env.example .env.local
pnpm dev
```

8. Open http://localhost:3000 and register a user at `/auth/register` (backend API runs on http://localhost:4000).

#### Contributions

Feel free to open issues or pull requests to contribute to the project.
