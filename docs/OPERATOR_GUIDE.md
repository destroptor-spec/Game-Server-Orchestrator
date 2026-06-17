# Operator Guide

## Instance Lifecycle

Lifecycle commands are queued jobs. Operators can run:

- start
- stop
- restart
- monitor
- update
- check-update
- backup
- update-lgsm
- test-alert

`stop`, `restart`, `force-update`, and `validate` require explicit confirmation. Jobs stream logs and record exit status.

## Adding a Server

Use `Add Server` from the fleet header:

1. Enter host name, address, SSH port, provisioner user, credential reference, and region label.
2. Select a LinuxGSM game. The wizard pre-fills script name, Linux user, install path, and default port.
3. Review instance name, Linux user, script name, install path, game port, and maintenance window.
4. Submit. The API creates the host, queues `test-ssh`, creates the instance, and optionally queues `auto-install`.

## Updates

Update checks detect available game updates. Applying updates defaults to maintenance windows. Emergency updates are available to admins and operators with confirmation.

## Config Editing

LinuxGSM config hierarchy is preserved:

1. `_default.cfg`: read-only.
2. `common.cfg`: shared editable overrides.
3. instance config: final editable overrides.

Secrets are redacted except for admins. Save operations should write through a temporary file and atomic move on the remote host.

## Backups

Backups use LGSM `backup`. The GUI records path, size, timestamp, command output, and failure reason.

## Notifications

Notification triggers include host unreachable, instance down, monitor restart, update available, update applied or failed, backup status, disk thresholds, job failures, login/security events, and file/config changes.
