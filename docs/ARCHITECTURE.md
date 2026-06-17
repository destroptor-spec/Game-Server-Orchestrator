# Architecture

This is a monorepo with a Go API, React frontend, PostgreSQL deployment support, and SSH execution against LinuxGSM hosts.

## High-Level Shape

```text
frontend React/Vite
  -> /api over browser session + CSRF
backend Go API
  -> store interface
     -> memory store for dev
     -> PostgreSQL-backed snapshot persistence for deployment
  -> job runner
     -> dry-run executor for safe local testing
     -> SSH executor for real hosts
remote Linux hosts
  -> LinuxGSM scripts remain source of truth
```

## Backend Boundaries

- `internal/httpapi`: HTTP routes, auth-gated handlers, JSON responses.
- `internal/domain`: shared domain models.
- `internal/store`: storage interface, memory store, PostgreSQL state persistence, migrations.
- `internal/jobs`: queues and runs command jobs.
- `internal/lgsm`: LGSM command allowlist, shell config helpers, file sandbox checks, SSH executor.
- `internal/auth`: password hashing and token generation.
- `internal/config`: environment loading.

## Frontend Boundaries

- `src/App.tsx`: current single-file dashboard and Add Server wizard.
- `src/api.ts`: API calls and local preview fallback data.
- `src/types.ts`: API/domain types mirrored from backend JSON.
- `src/styles.css`: dense operator UI styling.

## Data Model

The primary entities are users, sessions, hosts, games, instances, jobs, schedules, updates, notification channels, notifications, and audit events. See [API.md](API.md) for the public shape and `backend/internal/domain/models.go` for source types.

## Execution Model

LGSM lifecycle actions go through an allowlist and run as jobs. Dangerous actions require explicit confirmation. Non-LGSM actions, such as file operations and console input, also run as audited jobs where they mutate remote state.

For security constraints, read [SECURITY.md](SECURITY.md).

