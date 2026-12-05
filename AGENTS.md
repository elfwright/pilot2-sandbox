# AGENTS.md

A small creatives service. A user adds a creative, and a Temporal workflow tags it. `README.md`
describes the parts, the auth modes and the database rules; read it first.

## Layout

| Path | What | Check |
| --- | --- | --- |
| `backend/` | Go HTTP API (module `example.com/sandbox/backend`) | `go -C backend test ./...` |
| `database/` | golang-migrate migrations, `cmd/migrate`, `init/00-roles.sql`, `check_schema.py`, `rls_check.sql` | the `db-schema` workflow (`db-*` gate steps) |
| `orchestrator/` | Temporal worker and poller (Python 3.12) | `pytest` from the root |
| `frontend/` | React + Vite, tested with Jest + jsdom | `npm ci --prefix frontend && npm run test:ci --prefix frontend` |
| `api/openapi.yaml`, `schemas/` | The API contract and the tagging JSON schemas | `make generate` then `git add -N . && git diff --exit-code` |

## Generated code: never edit by hand

`backend/internal/models/`, `sdks/python/`, `sdks/typescript/` and `orchestrator/models/` are
written by `make generate` from `api/openapi.yaml` and `schemas/*.json`. To change them, change the
contract or a schema, then run:

```bash
mkdir -p .tools/openapi-generator && cp /opt/openapi-generator/*.jar .tools/openapi-generator/
make generate
```

Commit the regenerated files in the same change. The codegen check fails on any difference,
including new files. Then fix the hand-written code that uses them: `backend/internal/app/`,
`orchestrator/`, and `frontend/src/api.ts` (it imports `../../sdks/typescript`).

## Running the checks

```bash
go -C backend test ./...
python3 -m venv .venv && .venv/bin/pip install -r orchestrator/requirements.txt -r orchestrator/requirements-dev.txt
.venv/bin/python -m pytest              # pytest.ini limits it to orchestrator/tests
npm ci --prefix frontend && npm run test:ci --prefix frontend   # tsc --noEmit, then jest
```

Database checks against the run's scratch Postgres (`DATABASE_URL` is set):

```bash
psql -v ON_ERROR_STOP=1 -f database/init/00-roles.sql
PGSSLMODE=disable go -C database run ./cmd/migrate up
.venv/bin/python database/check_schema.py
PGSSLMODE=disable go -C database run ./cmd/migrate down
```

Formatting follows `.pre-commit-config.yaml`: `gofmt` for Go, ruff 0.17.5 for Python and
prettier 3.10.1 for `frontend/`, all skipping generated folders.

## Rules that are easy to break

- **Row-level security.** Every table with `organization_id` must `ENABLE` and
  `FORCE ROW LEVEL SECURITY` and have a policy on
  `current_setting('app.organization_id', true)`. `check_schema.py` fails otherwise.
- **Backend queries.** The backend connects as `rls_user` and runs every
  organization-scoped query through `PGStore.inOrg`, which sets the setting for that
  transaction only.
- **Global tables.** A new global table revokes `rls_user`'s writes, as `000001` does.
- **Migrations.** Files are `NNNNNN_name.up.sql` and `.down.sql` in `database/migrations/`. Take
  the next number after the integration branch's highest, renumber yours if another change took
  it first, and keep every `down` working: the gate runs `migrate down`.
- **Worker and poller.** They connect as the database owner (`DB_SUPERUSER`), which must be
  SUPERUSER or BYPASSRLS.
- **Workflow code.** `orchestrator/workflows.py` is replayed in Temporal's sandbox. Keep the
  database driver, I/O and nondeterminism out of it. Activities in `activities.py` get their
  database calls injected, so tests pass `tests/fakes.FakeDB`.
- **Test-only paths.** Test tokens (`Bearer test-<external org id>-<user|admin|unauthorized>`) and
  `AUTH_MODE=standin` are refused unless `ENV_TYPE=local`, and they must stay that way.
- **Cache.** Only settled creatives (`tagged`, `failed`) are cached, keyed with their organization.
  A hit for another organization falls through to the database.
