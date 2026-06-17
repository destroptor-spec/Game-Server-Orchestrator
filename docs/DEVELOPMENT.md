# Development

This is the shortest path to start work locally.

## Prerequisites

- Node.js and npm for frontend work.
- Go 1.23+ for backend work, or Podman with the Go container fallback.
- PostgreSQL only when testing `LGSMGUI_STORAGE=postgres`.

## Frontend

```bash
cd frontend
npm install
npm run dev
```

The dev server uses `http://localhost:5173` and proxies `/api` to `http://localhost:8080`.

## Backend

```bash
cd backend
export LGSMGUI_STORAGE=memory
export LGSMGUI_EXECUTOR=dry-run
go run ./cmd/api
```

If Go is not installed, use the Podman commands in [TESTING.md](TESTING.md) for compile/test verification.

## PostgreSQL Mode

```bash
export LGSMGUI_STORAGE=postgres
export DATABASE_URL='postgres://lgsm_gui:lgsm_gui@localhost:5432/lgsm_gui?sslmode=disable'
go run ./cmd/api
```

Migrations live in:

- `backend/migrations/0001_init.sql`
- `backend/internal/store/migrations/0001_init.sql`

Keep both copies aligned until migration packaging is refactored.

## SSH Mode

```bash
export LGSMGUI_EXECUTOR=ssh
```

Do this only when targeting real hosts. Credential refs and host setup are documented in [HOST_SETUP.md](HOST_SETUP.md).

## Docker Compose

```bash
docker compose -f deploy/compose.yaml up --build
```

The checked-in compose file defaults to dry-run execution for safety.

