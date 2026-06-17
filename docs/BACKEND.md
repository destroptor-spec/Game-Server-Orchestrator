# Backend Guide

Use this when changing Go code.

## Entry Points

- API process: `backend/cmd/api/main.go`.
- App wiring: `backend/internal/app/app.go`.
- Config: `backend/internal/config/config.go`.
- Routes: `backend/internal/httpapi/server.go`.
- Middleware/auth context: `backend/internal/httpapi/middleware.go`.

## Store Pattern

All handlers depend on `store.Store` from `backend/internal/store/store.go`.

Current implementations:

- `MemoryStore`: development and tests.
- `PostgresStore`: runs migrations and persists the memory snapshot to PostgreSQL `app_state`.

When adding an entity mutation:

1. Add the method to `Store`.
2. Implement it in `MemoryStore`.
3. Add a persistence wrapper in `PostgresStore`.
4. Add or update API handlers.
5. Update [API.md](API.md) if the public contract changes.

## Jobs and Commands

- LGSM lifecycle actions use `jobs.Runner.EnqueueInstanceAction`.
- Host checks use `jobs.Runner.EnqueueHostAction`.
- Other audited commands use `jobs.Runner.EnqueueRawCommand`.
- Command safety lives in `backend/internal/lgsm/commands.go`.

Do not bypass the runner for mutating remote operations.

## SSH Execution

Executors implement `lgsm.Executor`:

- `DryRunExecutor`: safe local/default mode.
- `SSHExecutor`: real remote command execution.

Runtime selection is controlled by `LGSMGUI_EXECUTOR`.

Credential refs are documented in [HOST_SETUP.md](HOST_SETUP.md).

## Backend Tests

Focused tests currently cover auth and LGSM helpers. See [TESTING.md](TESTING.md) for commands.

