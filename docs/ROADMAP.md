# Roadmap

This tracks useful next work without duplicating the implementation guides.

## Status

The production-readiness backlog below is complete. The backend builds cleanly,
`go vet` is clean, and every package with logic has tests (`crypto`, `lgsm`,
`jobs`, `notify`, `schedule`, `httpapi`, `store`, `auth`). The frontend
type-checks, builds, and has vitest coverage for the Add Server wizard and API
client.

## Completed

- AES-256-GCM secret encryption keyed from `LGSMGUI_APP_MASTER_KEY` (`internal/crypto`), with production-mode key validation that rejects the dev placeholder for ssh/postgres deployments.
- Managed SSH host-key verification (`known_hosts`/`tofu`/`insecure` modes) replacing `ssh.InsecureIgnoreHostKey`, with an in-process SSH server integration test.
- Job cancellation (`POST /api/jobs/{id}/cancel`) and per-host concurrency limits in the job runner.
- Real notification delivery adapters for email (SMTP), Discord, Slack, Telegram, and generic webhook (`internal/notify`); channel secrets encrypted at rest and redacted on every response; job failures dispatched to matching channels.
- Schedule reconciliation and maintenance-window runner (`internal/schedule`) with a standalone cron evaluator, started from `cmd/api`.
- Live SSE streaming for job logs and the instance console (incremental tail) replacing one-shot capture.
- Structured retention for job logs (`LGSMGUI_JOB_RETENTION`) and audit events (`LGSMGUI_AUDIT_RETENTION`).
- HTTP hardening: security headers, request body size limit (`LGSMGUI_MAX_BODY_BYTES`), and per-IP rate limiting on setup/login (`LGSMGUI_AUTH_RATE_LIMIT`).
- Backend route tests (auth/CSRF/roles/CRUD/redaction), store tests, and frontend tests for wizard derivation, dangerous-action confirmation, and the API client.
- Frontend reaches full backend parity: every API endpoint is reachable from the UI — login/logout, user/host/schedule/notification-channel CRUD (+ channel test), instance config save, lifecycle actions, update approve/defer, live job-log and console SSE with console input, a live sandboxed file browser (read/edit/upload/delete/extract/archive), and a host scan + import/adopt flow for existing servers. A typed API client wraps every route, covered by vitest.
- Instance status reconciliation: a successful `start`/`restart`/`monitor` marks the instance online and `stop` marks it offline, so the dashboard mirrors reality.
- Resource-leak fixes: a session janitor purges expired sessions on an interval, and the auth rate limiter evicts stale per-IP entries.
- PostgreSQL table-level repositories: replaced the `app_state` snapshot blob with per-row reads/writes against the normalized schema (in-memory read model loaded at startup, per-row upsert/delete on writes, sessions persisted across restart). Validated by an integration test against a real PostgreSQL instance.

## Remaining / Future

These require a real LinuxGSM/SFTP environment to implement responsibly and are
out of reach of the dry-run executor used for development and tests:

- SFTP-native file transfer for large uploads/downloads (current file ops go through the command executor and are bounded by the body-size limit).
- Host health and update detection from LGSM command output — needs a real LinuxGSM host to parse `details`/`check-update` output.
- Multi-replica session cache coherence (the in-memory read model is per-process; sessions are durable in PostgreSQL but a second replica won't see a new session until it reloads). Single-replica deployments are unaffected.
