# Decision Log

Keep this file short. Add a short entry when changing architecture direction.

## Current Decisions

### LinuxGSM Remains Source of Truth

The GUI wraps LGSM scripts. It does not replace LGSM lifecycle behavior with direct process control.

### Command Execution Goes Through Jobs

Remote mutating operations should be queued jobs with audit events, timestamps, status, exit code, and logs.

### Dry-Run Is Default

`LGSMGUI_EXECUTOR=dry-run` is the default so local UI/API work cannot accidentally mutate real hosts.

### SSH Is Opt-In

`LGSMGUI_EXECUTOR=ssh` enables real host execution. Credentials are referenced by `credentialRef` rather than pasted into normal API payloads.

### Storage Uses an Interface

Handlers depend on `store.Store`. The current PostgreSQL implementation persists the app snapshot after running relational migrations. A fuller SQL repository can replace that without changing handler code.

### Docs Stay Small

Prefer focused docs linked through [DOCS_INDEX.md](DOCS_INDEX.md). Avoid monolithic onboarding docs.

