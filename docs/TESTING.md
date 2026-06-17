# Testing

Run the smallest relevant checks during development and the full baseline before handing off.

## Frontend

```bash
cd frontend
npm run build
npm audit --audit-level=moderate
```

## Backend With Local Go

```bash
cd backend
go test ./...
go build -o /tmp/lgsm-gui-api ./cmd/api
gofmt -w ./cmd ./internal
```

## Backend With Podman Fallback

Use this when Go is not installed locally:

```bash
podman run --rm -v "$PWD/backend:/src:Z" -w /src golang:1.23 gofmt -w ./cmd ./internal
podman run --rm -v "$PWD/backend:/src:Z" -w /src golang:1.23 go test ./...
podman run --rm -v "$PWD/backend:/src:Z" -w /src golang:1.23 go build -o /tmp/lgsm-gui-api ./cmd/api
```

Avoid running multiple Podman Go commands against the same bind mount in parallel. It can cause transient mount permission errors.

## PostgreSQL Integration Test

The store package has an integration test for the table-level repositories that
is skipped unless `LGSMGUI_TEST_DATABASE_URL` is set. Run it against a throwaway
PostgreSQL using Podman (host network so the test container can reach it):

```bash
podman run -d --name lgsm-pg --network host \
  -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test \
  docker.io/library/postgres:16-alpine
# wait until: podman exec lgsm-pg pg_isready -U test -d test
podman run --rm --network host -v "$PWD/backend:/src:Z" -w /src \
  -e LGSMGUI_TEST_DATABASE_URL='postgres://test:test@127.0.0.1:5432/test?sslmode=disable' \
  golang:1.23 go test ./internal/store/ -run TestPostgresStoreRoundTrip -v
podman rm -f lgsm-pg
```

It verifies that every entity persists per-row, survives a reopen (restart),
and that updates/deletes and encrypted secrets round-trip.

## Dev Server Check

```bash
curl -I http://127.0.0.1:5173/
```

Expected: HTTP 200 from Vite.

## Current Test Coverage

Existing focused tests cover:

- Argon2id password verification.
- LGSM command allowlist confirmation behavior.
- LGSM shell config parsing/redaction.
- File sandbox path validation.

When adding routes or store behavior, add backend tests near the package being changed.

