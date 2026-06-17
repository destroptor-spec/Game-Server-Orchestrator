# Agent Entry Point

Read this file before changing the project. It is intentionally short.

## Start Here

1. Read [docs/START_HERE.md](docs/START_HERE.md).
2. Read only the focused doc for the area you are touching:
   - Backend/API: [docs/BACKEND.md](docs/BACKEND.md), then [docs/API.md](docs/API.md).
   - Frontend/UI: [docs/FRONTEND.md](docs/FRONTEND.md).
   - Local setup/testing: [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md), [docs/TESTING.md](docs/TESTING.md).
   - Host/SSH behavior: [docs/HOST_SETUP.md](docs/HOST_SETUP.md), [docs/SECURITY.md](docs/SECURITY.md).
   - Product flows: [docs/WORKFLOWS.md](docs/WORKFLOWS.md), [docs/OPERATOR_GUIDE.md](docs/OPERATOR_GUIDE.md).

## Project Rules

- Keep LinuxGSM as the source of truth. Do not replace LGSM lifecycle behavior with direct process control.
- Preserve the command allowlist and dangerous-action confirmation path.
- Keep remote file operations scoped to instance allowed roots.
- Keep docs updated with behavior changes, especially API, SSH, security, and operator flows.
- Prefer small docs that link to deeper docs. Do not create a single large catch-all guide.

## Verification Baseline

Use [docs/TESTING.md](docs/TESTING.md). At minimum, run frontend build/audit and backend tests/build through local Go or the Podman fallback.

