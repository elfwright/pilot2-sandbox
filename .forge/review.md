# Review

- **Generated folders.** `backend/internal/models/`, `sdks/` and `orchestrator/models/` change
  only together with `api/openapi.yaml` or `schemas/`, and only as `make generate` writes them. A
  hand edit there, or a contract change without them, fails the codegen check.
- **Migrations.**
  - Numbering: the next free six-digit number, with no gap or duplicate against the target
    branch, and both `.up.sql` and `.down.sql`.
  - Down: undoes up exactly.
  - Organization data: a table with `organization_id` must ENABLE and FORCE RLS, with a policy
    `USING` and `WITH CHECK` on `NULLIF(current_setting('app.organization_id', true), '')::uuid`.
  - Never accept a change that disables RLS, drops a policy or grants `rls_user` writes on a
    global table without an explicit reason in the spec.
- **Backend data access.** Creative queries go through `PGStore.inOrg` (a transaction-local
  setting), never a session-level `SET`. No query trusts an organization id from the request
  body. Cached entries keep their `OrgID` and are served only to it, and only settled creatives
  are cached.
- **Auth.** Test tokens and `AUTH_MODE=standin` stay refused outside `ENV_TYPE=local`
  (`config.go`, `auth.go`). Clerk tokens still require the authorized party to equal
  `CORS_ORIGIN`.
- **Orchestrator.**
  - `workflows.py` imports no database driver or I/O.
  - Retries are bounded (`MAX_ATTEMPTS`), and every failure path ends in `mark_failed`.
  - `save_result` still changes only `pending` rows.
  - Workflow ids stay `tag-<creative id>` with `REJECT_DUPLICATE`.
- **Secrets.** Development values (`rls_user_password`, `sandbox_password`) stay local values.
  No real keys go into code, compose or tests.
