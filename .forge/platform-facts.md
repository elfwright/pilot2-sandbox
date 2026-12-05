# Platform facts

## The image (`.forge/runner.Dockerfile`)

- Python 3.12 (`python3`, `pip`) on Debian trixie, with git, make, gcc, curl.
- Go 1.23 at `/usr/local/go` (CI's version). `GOTOOLCHAIN` is left at Go's default.
- Node 22 with npm and npx.
- Java 17 at `/opt/java/openjdk`, and the openapi-generator 7.28.0 jar at
  `/opt/openapi-generator/7.28.0.jar`. The version is the one `openapitools.json` pins.
- psql 16 and pg_isready in `/usr/lib/postgresql/16/bin`. No Postgres server binaries.
- The Temporal CLI (`temporal`), so `orchestrator/tests/test_workflow.py` runs here instead of
  being skipped, and `temporal server start-dev` gives the stack its Temporal server.
- No Redis server and no Docker. `docker compose` is not available in runs, so start the stack
  piece by piece instead (see `.forge/qa.md`).

## Services beside each run

- **Postgres 16** (`postgres:16`) on `127.0.0.1:5432`. Each run and each gate gets its own scratch
  database there. `DATABASE_URL`, `PGHOST`, `PGPORT`, `PGUSER` and `PGDATABASE` name it, so a bare
  `psql` connects to it. The URL looks like `postgresql://forge@127.0.0.1:5432/<db>`, with no
  password and no `sslmode`.
  - `database/cmd/migrate` uses lib/pq, which assumes `sslmode=require` and fails against this
    server. Run it as `PGSSLMODE=disable go -C database run ./cmd/migrate up` (or `down`).
    psql and psycopg need no such setting.
  - Roles are server-wide. `database/init/00-roles.sql` creates `rls_user` (password
    `rls_user_password`) only if it is missing, so running it again is safe.
- **A headless Chrome** (`chromedp/headless-shell`) serves DevTools on `127.0.0.1:9222` and shares
  the run's loopback. It reaches a dev server on `127.0.0.1:<port>`.

## Caches and the gate

- `GOMODCACHE`, `GOCACHE` and `PIP_CACHE_DIR` point into the repository's package store in
  runs. In merge gates, `GOMODCACHE` names a copy of the gates' module cache.
- The merge gate (`.forge/gate.json`) runs in a fresh checkout. It starts with every CI workflow's
  work in one sequence: `make generate` plus the diff check, the backend's `go test`, the
  frontend's `npm run test:ci`, `pytest` in `.venv`, then the `db-schema` workflow's steps
  against the scratch database. `backend-test`, `frontend-test` and `orchestrator-test` run
  beside the steps after them.

## Network

- `make generate` fetches the npm wrapper `@openapitools/openapi-generator-cli@2.44.0` through
  npx. It also fetches `go-jsonschema` from the Go module proxy and `requirements-codegen.txt`
  from PyPI.
- The generator jar comes from Maven Central unless `.tools/openapi-generator/7.28.0.jar` is
  already there. Copy it from the image first:
  `mkdir -p .tools/openapi-generator && cp /opt/openapi-generator/*.jar .tools/openapi-generator/`.
  The gate does the same.
- If `openapitools.json` moves to another generator version, update the jar's image tag and file
  name in `.forge/runner.Dockerfile` in the same change.
