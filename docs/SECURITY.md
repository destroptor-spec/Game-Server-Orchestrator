# Security Model

## Roles

- `admin`: full control, user management, host onboarding, secret config visibility, notification secrets, destructive operations.
- `operator`: lifecycle actions, non-secret config edits, schedules, updates, backups, and guarded console input.
- `viewer`: read-only fleet, job, update, notification, and audit-adjacent views.

## Sessions

Passwords are hashed with Argon2id. Sessions use HTTP-only cookies and mutating requests require a matching CSRF token. Deployments should terminate TLS at nginx, a load balancer, or the Go server.

## SSH Credentials

Provisioner accounts should be sudo-capable only for the commands required to create Linux users, install LinuxGSM dependencies, and execute approved scripts. Store SSH keys and passwords encrypted at rest with `LGSMGUI_APP_MASTER_KEY`.

## Host Key Verification

The SSH executor verifies the remote host key on every connection. `LGSMGUI_SSH_HOST_KEY_MODE` selects the policy:

- `known_hosts` (default): the key must already be present in `LGSMGUI_SSH_KNOWN_HOSTS` (defaults to `~/.ssh/known_hosts`). Unknown or changed keys are rejected.
- `tofu`: trust on first use. The first key seen for a host is recorded; later changes are rejected.
- `insecure`: verification disabled. Only for trusted lab networks; logged as a warning at startup.

## Master Key

`LGSMGUI_APP_MASTER_KEY` derives the AES-256-GCM key used to encrypt secret material at rest. It must be at least 16 bytes, and the shipped development placeholder is rejected at startup whenever `LGSMGUI_EXECUTOR=ssh` or `LGSMGUI_STORAGE=postgres`.

## LGSM Command Boundary

The backend validates actions against an allowlist before building script commands. LGSM remains the execution source of truth. The GUI does not directly manipulate game server processes except for controlled console and file operations.

Dangerous actions require confirmation:

- `install`
- `auto-install`
- `stop`
- `restart`
- `force-update`
- `validate`

## File Manager

File operations are restricted to per-instance allowed roots:

- LinuxGSM config directory
- game server config paths
- `serverfiles`
- logs
- backups
- detected mod or content directories

The path sandbox rejects absolute paths, `..` traversal, hidden credential reads, and symlink escapes. Text/config files should be snapshotted before overwrite or delete.

## Secrets

Secrets include SSH private keys, webhook URLs, bot tokens, SMTP credentials, API keys, and config values with names containing password, token, secret, webhook, steamuser, or steampass. Non-admin users receive redacted values.

