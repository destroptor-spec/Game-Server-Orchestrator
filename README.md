# LGSM Fleet Web GUI

LGSM Fleet Web GUI is a control plane for managing LinuxGSM game-server fleets over SSH. It keeps LGSM as the source of truth for lifecycle, update, backup, monitor, console, and config behavior while adding centralized users, roles, scheduling, notifications, audit logs, and a browser UI.

This repository is organized as a monorepo:

- `backend/`: Go HTTP API, auth/session handling, LGSM command orchestration, jobs, audit, and PostgreSQL migrations.
- `frontend/`: React/Vite TypeScript operational dashboard.
- `docs/`: API, operator, host setup, and security guidance.
- `deploy/`: Docker Compose, nginx, and systemd examples.

## Documentation

Start with [docs/START_HERE.md](docs/START_HERE.md). The full documentation map is [docs/DOCS_INDEX.md](docs/DOCS_INDEX.md). Future coding agents should also read [AGENTS.md](AGENTS.md).

## Current LGSM Assumptions

The implementation follows the LinuxGSM documentation for:

- Script command model: `./gameserver start`, `stop`, `restart`, `monitor`, `update`, `check-update`, `force-update`, `validate`, `backup`, `update-lgsm`, `console`, and `details`.
- Config hierarchy: `_default.cfg` is read-only, `common.cfg` applies shared overrides, and the instance config is loaded last.
- Multi-instance layout: each instance gets its own script name because LinuxGSM uses that name for its tmux session identity.
- Cron-compatible scheduling for monitor, update checks, restarts, backups, and LinuxGSM self-updates.

Sources:

- https://docs.linuxgsm.com/commands
- https://docs.linuxgsm.com/configuration/linuxgsm-config
- https://docs.linuxgsm.com/configuration/multiple-game-servers
- https://docs.linuxgsm.com/configuration/cronjobs

## Local Development

Frontend:

```bash
cd frontend
npm install
npm run dev
```

Backend:

```bash
cd backend
export LGSMGUI_STORAGE=memory
export LGSMGUI_EXECUTOR=dry-run
go run ./cmd/api
```

Use `LGSMGUI_EXECUTOR=ssh` when you are ready to run commands on real hosts. Host credential references support `agent`, `keyfile:/path/to/private_key`, `keyenv:ENV_VAR`, and `passwordenv:ENV_VAR`.

Docker Compose with PostgreSQL:

```bash
docker compose -f deploy/compose.yaml up --build
```

The frontend defaults to `http://localhost:5173` and proxies API requests to `http://localhost:8080`.

## Security Defaults

- First admin is created through `POST /api/setup`.
- Roles are `admin`, `operator`, and `viewer`.
- Passwords use Argon2id.
- Browser sessions are HTTP-only cookies.
- Mutating requests require a CSRF token header once a session exists.
- SSH credentials, webhook secrets, bot tokens, and SMTP credentials are expected to be encrypted with the configured app master key before storage.
- LGSM commands run through an allowlist and dangerous actions require explicit confirmation.

## Add Game Server Flow

The frontend includes an Add Server wizard. It collects host SSH details, queues a host SSH test, lets the operator select a LinuxGSM game, creates the instance record with unique script name and sandbox roots, and can queue `auto-install` immediately after creation.
