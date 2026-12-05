# QA

Start the stack piece by piece: runs have no Docker, so `docker compose` is not available. Run
from the repository root. Logs go to `/tmp`.

```bash
# Database: the role, the schema and the stand-in organization
psql -v ON_ERROR_STOP=1 -f database/init/00-roles.sql
PGSSLMODE=disable go -C database run ./cmd/migrate up
psql -v ON_ERROR_STOP=1 -c "INSERT INTO organizations (id, name, external_org_id) VALUES ('00000000-0000-4000-8000-00000000a001', 'Local', 'local') ON CONFLICT DO NOTHING"
psql -tAc "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user"  # must be t for the worker

# Temporal
temporal server start-dev --headless --ip 127.0.0.1 --port 7233 >/tmp/temporal.log 2>&1 &

# Backend on :8082 (no REDIS_HOST, so the cache is off and responses carry no X-Cache)
export QA_LOGIN_USER="${QA_LOGIN_USER:-qa@example.test}" QA_LOGIN_PASSWORD="${QA_LOGIN_PASSWORD:-qa-password}"
ENV_TYPE=local AUTH_MODE=standin PORT=8082 CORS_ORIGIN=http://127.0.0.1:5173 \
  DB_HOST="$PGHOST" DB_PORT="$PGPORT" DB_NAME="$PGDATABASE" DB_USER=rls_user DB_PASSWORD=rls_user_password \
  SESSION_SIGNING_KEY="$(python3 -c 'import secrets; print(secrets.token_hex(32))')" \
  STANDIN_ORG_ID=00000000-0000-4000-8000-00000000a001 \
  go -C backend run ./cmd/server >/tmp/backend.log 2>&1 &

# Worker and poller (as the database owner)
[ -x .venv/bin/python ] || { python3 -m venv .venv && .venv/bin/pip install -r orchestrator/requirements.txt; }
export ENV_TYPE=local DB_HOST="$PGHOST" DB_PORT="$PGPORT" DB_NAME="$PGDATABASE" DB_SUPERUSER="$PGUSER" \
  TEMPORAL_SERVER_ADDRESS=127.0.0.1:7233 TAGGER_URL=https://tagger.invalid
.venv/bin/python -m orchestrator.worker >/tmp/worker.log 2>&1 &
.venv/bin/python -m orchestrator.poller >/tmp/poller.log 2>&1 &

# Frontend on :5173, for the browser at 127.0.0.1:9222
npm ci --prefix frontend
VITE_API_BASE_URL=http://127.0.0.1:8082 npm run dev --prefix frontend -- --host 127.0.0.1 --port 5173 --strictPort >/tmp/vite.log 2>&1 &
```

Open `http://127.0.0.1:5173`, not `localhost`: the backend sends CORS headers only to the exact
origin in `CORS_ORIGIN`.

## What to expect

- **Test-user tagging.** A creative added with `Authorization: Bearer test-local-user` is a test
  user's. It starts `pending`, then the poller (every 2 s) and the mock tagger make it `tagged`.
  The tag is `display-banner` when the name contains "banner", `video` for "video", and `general`
  otherwise.
- **Rejected tagging.** A test user's creative named exactly `FAIL_TAGGING_USER_REQUEST_ERROR`
  ends `failed` at once.
- **Stand-in login.** Creatives added after signing in with `QA_LOGIN_USER` are not a test
  user's. They go to `TAGGER_URL`, which answers nothing here, so they end `failed` with
  "tagging failed after 3 attempts: …" after a few seconds. That is expected, not a defect.
- **Organization isolation.** Add a second organization (another `external_org_id`). Its test
  user gets 404 on the first one's creative and does not see it in the list.
- **Bad tokens.** `test-local-unauthorized` gets 403. A malformed or unknown token gets 401.
- **Cache.** Cache behavior (`X-Cache: hit|miss`, settled creatives only) needs Redis, which runs
  do not have. The miniredis tests in `backend/internal/app/server_test.go` cover it.

## Failing a list refresh while a creative is pending

The creatives page refreshes its list every 3 s only while a creative is pending. To exercise its alerts from the browser:

```bash
# Act as the test user in the browser, so the mock tagger tags creatives added from the page
agent-browser open http://127.0.0.1:5173
agent-browser eval 'sessionStorage.setItem("sandbox.session","test-local-user")'
agent-browser reload

# Keep a creative pending: stop the poller before adding it from the page
kill $(pgrep -f '^.venv/bin/python -m orchestrator.poller')

# GET /v1/creatives answers HTTP 500 ("Loading creatives failed."); POST fails too, as its RETURNING needs SELECT
psql -c "REVOKE SELECT ON creatives FROM rls_user"
# Only POST /v1/creatives answers HTTP 500 ("Adding the creative failed.")
psql -c "REVOKE INSERT ON creatives FROM rls_user"

# Let tagging finish: start the poller again (with the worker's environment exported above)
.venv/bin/python -m orchestrator.poller >>/tmp/poller.log 2>&1 &

# Undo the failures, then wait for the next refresh
psql -c "GRANT SELECT ON creatives TO rls_user"
psql -c "GRANT INSERT ON creatives TO rls_user"
```

To hold a list request in flight for a few seconds (to see "Loading…" during a first load, or the page while a Try again retry is pending), lock the table from a second session. Then reload the page or click Try again within that window. The GET waits on the lock and answers once it is released (500 if SELECT is still revoked):

```bash
psql -c "BEGIN; LOCK TABLE creatives IN ACCESS EXCLUSIVE MODE; SELECT pg_sleep(6); COMMIT;" &
```

For the organization-isolation check, the second organization is:

```bash
psql -v ON_ERROR_STOP=1 -c "INSERT INTO organizations (id, name, external_org_id) VALUES ('00000000-0000-4000-8000-00000000b002', 'Other', 'other') ON CONFLICT DO NOTHING"
```

Its test user is `Bearer test-other-user`.
