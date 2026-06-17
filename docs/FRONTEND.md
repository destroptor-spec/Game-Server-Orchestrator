# Frontend Guide

Use this when changing React or CSS.

## Stack

- React + TypeScript.
- Vite.
- `lucide-react` for icons.
- Plain CSS in `src/styles.css`.

## Main Files

- `frontend/src/App.tsx`: dashboard, views, Add Server wizard.
- `frontend/src/api.ts`: API calls, CSRF header helper, local preview data.
- `frontend/src/types.ts`: frontend API types.
- `frontend/src/styles.css`: layout and visual system.

## UI Direction

This is an operator control panel, not a landing page.

- Prioritize dense, scannable tables and panels.
- Keep controls direct and predictable.
- Use clear status language: healthy/online/succeeded, degraded/running/detected, failed/unhealthy/offline.
- Use icons in tool buttons where helpful.
- Avoid marketing copy, decorative cards, and hero sections.

## Add Server Wizard

The wizard is in `App.tsx` and performs:

1. Host details.
2. Game selection.
3. Instance/install review.
4. API calls: create host, queue SSH test, create instance, optionally queue `auto-install`.

If the backend is unavailable, the app uses local preview data from `api.ts`.

## Frontend Verification

See [TESTING.md](TESTING.md). Minimum checks are `npm run build` and `npm audit --audit-level=moderate`.

