# API Reference

All endpoints live under `/api` and return JSON unless noted. Browser sessions use the `lgsm_gui_session` HTTP-only cookie. Mutating requests made with a session must include `X-CSRF-Token`.

Responses carry baseline security headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`). Request bodies are capped at `LGSMGUI_MAX_BODY_BYTES` (default 8 MiB). `POST /api/setup` and `POST /api/auth/login` are rate limited per client IP (`LGSMGUI_AUTH_RATE_LIMIT` per minute, default 20); exceeding the limit returns `429`.

## Setup and Auth

- `POST /api/setup`: create the first admin. Body: `{ "name": "...", "email": "...", "password": "..." }`.
- `POST /api/auth/login`: authenticate a local user.
- `POST /api/auth/logout`: revoke the current session.
- `GET /api/auth/session`: return the current user and CSRF token.

## Users

Admin role required.

- `GET /api/users`
- `POST /api/users`
- `PATCH /api/users/{id}`
- `DELETE /api/users/{id}`

Roles are `admin`, `operator`, and `viewer`.

## Hosts

Admin or operator role required.

- `GET /api/hosts`
- `POST /api/hosts`
- `PATCH /api/hosts/{id}`
- `DELETE /api/hosts/{id}`
- `POST /api/hosts/{id}/test-ssh`
- `POST /api/hosts/{id}/scan-lgsm`

Host actions create jobs. The SSH execution adapter is the boundary for OS detection, sudo checks, package checks, dependency installation, and LGSM script discovery.

`credentialRef` accepts `agent`, `keyfile:/path`, `keyenv:ENV_VAR`, or `passwordenv:ENV_VAR`.

## Games

- `GET /api/games`

The game catalog is seeded with LinuxGSM script names and can be extended from LinuxGSM metadata.

## Instances

- `GET /api/instances`
- `POST /api/instances`
- `GET /api/instances/{id}`
- `PATCH /api/instances/{id}/config`
- `POST /api/instances/{id}/actions/{action}`

Supported actions are:

- `install`
- `auto-install`
- `start`
- `stop`
- `restart`
- `monitor`
- `update`
- `check-update`
- `force-update`
- `validate`
- `backup`
- `update-lgsm`
- `test-alert`
- `details`

Dangerous actions require `{ "confirmed": true }`.

## Console

- `GET /api/instances/{id}/console/stream`: live server-sent event stream. The server re-captures the tmux pane on an interval and emits only newly appended lines until the client disconnects.
- `POST /api/instances/{id}/console/input`: guarded tmux input. Console input is audited.

Console input is queued as a job that runs `tmux send-keys` against the LinuxGSM script/tmux session name.

## Files

- `GET /api/instances/{id}/files`
- `GET /api/instances/{id}/files/*path`
- `PUT /api/instances/{id}/files/*path`
- `DELETE /api/instances/{id}/files/*path`
- `POST /api/instances/{id}/files/upload`
- `POST /api/instances/{id}/files/extract`
- `POST /api/instances/{id}/files/archive`

File access is scoped to instance allowed roots. Absolute paths, traversal, symlink escapes, and hidden credential reads are blocked by default.

`GET /api/instances/{id}/files?root=serverfiles&path=cfg` lists a remote directory through the configured executor. Mutating file operations create queued jobs and snapshot existing text/config files before overwrite or delete.

## Schedules

- `GET /api/schedules`
- `POST /api/schedules`
- `PATCH /api/schedules/{id}`
- `DELETE /api/schedules/{id}`

Schedules cover monitor, update checks, backup, restart, update-lgsm, and custom LGSM command jobs.

## Updates

- `GET /api/updates`
- `POST /api/updates/{id}/approve`
- `POST /api/updates/{id}/defer`

The default policy is approval plus maintenance-window execution.

Approve accepts `{ "runNow": true }` to queue an immediate LGSM `update` job. Defer requires `{ "deferredTo": "2026-06-09T03:00:00Z" }`.

## Notifications

- `GET /api/notification-channels`
- `POST /api/notification-channels`
- `PATCH /api/notification-channels/{id}`
- `DELETE /api/notification-channels/{id}`
- `POST /api/notification-channels/{id}/test`
- `GET /api/notifications`

Channel types are `webhook`, `discord`, `slack`, `telegram`, and `email`. Non-secret settings go in `config` (e.g. SMTP `host`/`port`/`from`/`to`/`username`, Telegram `chatId`); the single sensitive credential (webhook URL, bot token, or SMTP password) goes in `secret` and is encrypted at rest. The API never returns `secret`; instead each channel reports `secretSet: true|false`.

`POST /api/notification-channels/{id}/test` performs a real delivery to the channel and returns `502` with the delivery error if it fails. Failures (including job failures) are also dispatched to every channel whose severity threshold and filters match.

## Jobs and Audit

- `GET /api/jobs`
- `GET /api/jobs/{id}`
- `GET /api/jobs/{id}/stream`: live SSE stream of log lines as they are appended, ending with a `done` event carrying the terminal status.
- `POST /api/jobs/{id}/cancel`: cancel a queued or running job (admin/operator). Returns `409` if the job is already in a terminal state.
- `GET /api/audit`

Every mutating operation creates an audit event. LGSM actions create queued jobs with command, actor, instance, exit code, timestamps, and log lines. Jobs run under a per-host concurrency limit (`LGSMGUI_HOST_CONCURRENCY`); job logs and audit events are retained up to `LGSMGUI_JOB_RETENTION` / `LGSMGUI_AUDIT_RETENTION`.
