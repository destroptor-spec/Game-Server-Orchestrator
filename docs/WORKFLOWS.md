# Workflows

This document summarizes product flows. Detailed endpoint shapes are in [API.md](API.md).

## First Setup

1. Start backend and frontend.
2. Open the frontend.
3. Use setup mode to create the first admin.
4. Log in and use the dashboard.

## Add Game Server

Frontend path: `Add Server`.

Backend calls:

1. `POST /api/hosts`
2. `POST /api/hosts/{id}/test-ssh`
3. `POST /api/instances`
4. Optional: `POST /api/instances/{id}/actions/auto-install`

The wizard sets a unique LinuxGSM script name, install path, default port, maintenance window, and instance sandbox roots.

## Run Instance Action

1. Select an instance.
2. Click start, stop, restart, update, or monitor.
3. Backend validates the action allowlist.
4. Dangerous actions require confirmation.
5. A job is queued and audited.

## File Operation

1. Request path is resolved inside an allowed root.
2. Hidden credential paths and traversal are rejected.
3. Mutating operations queue a job.
4. Existing text/config files are snapshotted before overwrite/delete.

## Console Input

1. Operator enters command text.
2. Backend queues a `tmux send-keys` job.
3. Input is audited with actor, instance, and command text.

## Update Approval

1. Update is detected and listed in `/api/updates`.
2. Operator approves or defers it.
3. `runNow: true` queues an immediate LGSM `update` job.
4. Otherwise, scheduling policy decides when to run.

## Notification Test

1. Admin creates or selects a notification channel.
2. Test creates an in-app notification and audit event.
3. External delivery adapters can be added behind the channel model.

