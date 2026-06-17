# Start Here

This project is a web control plane for LinuxGSM fleets. It has:

- Go backend API in `backend/`.
- React/Vite frontend in `frontend/`.
- PostgreSQL deployment support in `deploy/`.
- Operator and API docs in `docs/`.

Read this page first, then jump to the focused guide for the task.

## Fast Orientation

- Product goal: manage multiple Linux hosts and LinuxGSM game servers over SSH.
- Backend entrypoint: `backend/cmd/api/main.go`.
- HTTP routes: `backend/internal/httpapi/server.go`.
- Domain types: `backend/internal/domain/models.go`.
- Store interface and implementations: `backend/internal/store/`.
- LGSM command/config/path/SSH helpers: `backend/internal/lgsm/`.
- Job runner: `backend/internal/jobs/runner.go`.
- Frontend app: `frontend/src/App.tsx`.
- Frontend API client: `frontend/src/api.ts`.
- Frontend types: `frontend/src/types.ts`.

## Read Next

- Architecture map: [ARCHITECTURE.md](ARCHITECTURE.md).
- Backend work: [BACKEND.md](BACKEND.md).
- Frontend work: [FRONTEND.md](FRONTEND.md).
- Development setup: [DEVELOPMENT.md](DEVELOPMENT.md).
- Testing: [TESTING.md](TESTING.md).
- Current workflows: [WORKFLOWS.md](WORKFLOWS.md).
- Security model: [SECURITY.md](SECURITY.md).
- API reference: [API.md](API.md).
- Host setup: [HOST_SETUP.md](HOST_SETUP.md).
- Operator guide: [OPERATOR_GUIDE.md](OPERATOR_GUIDE.md).
- Roadmap and gaps: [ROADMAP.md](ROADMAP.md).
- Decision log: [DECISIONS.md](DECISIONS.md).

## Current Runtime Modes

- `LGSMGUI_STORAGE=memory`: in-process store for development.
- `LGSMGUI_STORAGE=postgres`: applies migrations and persists app state to PostgreSQL.
- `LGSMGUI_EXECUTOR=dry-run`: safe default, commands do not reach remote hosts.
- `LGSMGUI_EXECUTOR=ssh`: executes commands on configured hosts.

For SSH credential options, read [HOST_SETUP.md](HOST_SETUP.md).

