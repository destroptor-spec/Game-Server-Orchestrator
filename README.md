# LGSM Fleet Web GUI

LGSM Fleet Web GUI is a control plane for managing LinuxGSM game-server fleets over SSH. It keeps LGSM as the source of truth for lifecycle, update, backup, monitor, console, and config behavior while adding centralized users, roles, scheduling, notifications, audit logs, and a browser UI.

This repository is organized as a monorepo:

- `backend/`: Go HTTP API, auth/session handling, LGSM command orchestration, jobs, audit, and PostgreSQL migrations.
- `frontend/`: React/Vite TypeScript operational dashboard.
- `docs/`: API, operator, host setup, and security guidance.
- `deploy/`: Docker Compose, nginx, and systemd examples.

## Features

**Fleet & lifecycle**

- Host onboarding over SSH with managed host-key verification (`known_hosts` / trust-on-first-use / insecure modes).
- LinuxGSM lifecycle actions (start, stop, restart, monitor, update, check-update, force-update, validate, backup, update-lgsm) run as audited, queued jobs with **cancellation** and **per-host concurrency limits**.
- Instance status reconciles from job results (start/restart/monitor → online, stop → offline).
- **Import existing servers**: scan a host for installed LinuxGSM scripts and adopt them as instances without reinstalling.

**Operations**

- **Live SSE streaming** of job logs and the instance console, with guarded console input.
- **Sandboxed file manager** scoped to per-instance allowed roots — browse, edit, upload, delete, archive, and extract — with absolute-path, traversal, symlink, and hidden-credential protections.
- Config editing that preserves the LinuxGSM `_default` / `common` / instance hierarchy.
- **Cron scheduler** with maintenance-window enforcement for monitor, update, backup, restart, and self-update jobs.
- Update center with approve, approve-and-run, and defer.

**Notifications**

- Real delivery to generic **webhook, Discord, Slack, Telegram, and SMTP email**. Channel secrets are encrypted at rest, and job failures/events are dispatched to matching channels by severity and filters.

**Security**

- Role-based access control (admin / operator / viewer), Argon2id passwords, HTTP-only session cookies, and CSRF protection on mutations.
- **AES-256-GCM encryption at rest** for secret material, keyed from the app master key (the development placeholder is rejected in `ssh`/`postgres` modes).
- Security headers, request body-size limits, and per-IP rate limiting on the setup/login endpoints.
- Structured retention for job logs and audit events, plus an expired-session janitor.

**Persistence**

- In-memory store for development; **PostgreSQL with table-level repositories** for production (per-row reads/writes, sessions durable across restart).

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

This is a monorepo: the Node project lives in `frontend/` and the Go API in `backend/`. The root `package.json` carries only convenience scripts (it has no dependencies) that delegate to `frontend/`, and the `Makefile` orchestrates both halves — so you can drive everything from the repo root:

```bash
npm run install:frontend   # install frontend deps (or: cd frontend && npm install)
npm run dev                # frontend dev server (delegates to frontend/)
npm run build              # type-check + build the frontend
npm test                   # run the frontend test suite
npm run backend            # run the API in memory/dry-run mode
# or use the Makefile: make dev | make test | make build
```

Frontend directly:

```bash
cd frontend
npm install
npm run dev
```

Backend directly:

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

See [`.env.example`](.env.example) for the full set of configuration variables (executor and storage modes, host-key policy, retention caps, body-size and rate limits). `LGSMGUI_APP_MASTER_KEY` must be set to a unique value whenever `LGSMGUI_EXECUTOR=ssh` or `LGSMGUI_STORAGE=postgres`.

## Security Defaults

- First admin is created through `POST /api/setup`.
- Roles are `admin`, `operator`, and `viewer`.
- Passwords use Argon2id; browser sessions are HTTP-only cookies, and mutating requests require a CSRF token header once a session exists.
- SSH credentials, webhook secrets, bot tokens, and SMTP credentials are encrypted at rest (AES-256-GCM) using `LGSMGUI_APP_MASTER_KEY`; secrets are never returned by the API.
- SSH connections verify the host key against a managed `known_hosts` file (configurable; trust-on-first-use and insecure modes are available for lab use).
- The setup and login endpoints are rate limited per client IP, responses carry baseline security headers, and request bodies are size-capped.
- LGSM commands run through an allowlist, and dangerous actions require explicit confirmation.

## Server Onboarding

The frontend offers two paths to bring servers under management:

- **Add Server wizard** — collects host SSH details, queues a host SSH test, lets the operator pick a LinuxGSM game (pre-filling script name, user, install path, and port), creates the instance with a unique script name and sandbox roots, and can queue `auto-install` immediately.
- **Import existing** — scans a host for already-installed LinuxGSM servers, derives each candidate's install path, Linux user, and script name, and adopts it as an instance **without** reinstalling.
