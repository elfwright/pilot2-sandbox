# Build

- **Generated code.** Change `api/openapi.yaml` or `schemas/*.json`, never the generated
  folders. Then run
  `mkdir -p .tools/openapi-generator && cp /opt/openapi-generator/*.jar .tools/openapi-generator/ && make generate`
  and commit everything it rewrote. `git add -N . && git diff --stat` shows what that is.
- **Go.** The backend and `database/` are separate modules: run `go` with `-C backend` or
  `-C database`, and `gofmt -w` what you touch. `go -C backend vet ./...` is cheap; CI does not
  run it.
- **Python.** Use a venv in `.venv` (git-ignored):
  `python3 -m venv .venv && .venv/bin/pip install -r orchestrator/requirements.txt -r orchestrator/requirements-dev.txt`,
  then `.venv/bin/python -m pytest`. Tests use `asyncio_mode = auto`, so async tests need no
  decorator. Pass fakes (`orchestrator/tests/fakes.py`) instead of touching a database.
  `test_workflow.py` runs against a real `temporal` dev server, which the image provides.
- **Frontend.** `npm ci --prefix frontend`, then `npm run test:ci --prefix frontend` runs
  `tsc --noEmit` (it also type-checks `../sdks/typescript`) and Jest. Tests stub
  `globalThis.fetch`; follow `src/App.test.tsx`.
- **Migrations.** Prove a migration both ways against the scratch database:
  `PGSSLMODE=disable go -C database run ./cmd/migrate up`, then
  `.venv/bin/python database/check_schema.py`, then `... migrate down`. Run
  `database/init/00-roles.sql` first if `rls_user` is missing.
- **Keep paths with their files.** If you rename or add a test or migration path, update the
  `.forge/gate.json` steps or `.forge/migrations.json` inputs that name it.
