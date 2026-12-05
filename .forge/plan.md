# Plan

- **Name the parts.** List which parts a change touches: `backend/`, `database/`,
  `orchestrator/`, `frontend/`, or the contract (`api/openapi.yaml`, `schemas/`). Each part has
  its own toolchain and tests.
- **Contract changes come first.** Plan the edit to `api/openapi.yaml` or `schemas/*.json` and a
  `make generate` before the code that uses the generated types. Commit the regenerated folders
  with it, never hand-edited.
- **New data needs migrations.** Plan a new `database/migrations/NNNNNN_*.up.sql` and its
  `.down.sql`, numbered after the integration branch's highest. Give a table with
  `organization_id` ENABLE and FORCE row-level security and a policy in the same migration. A
  global table revokes `rls_user`'s writes.
- **Backend and orchestrator see data differently.** The backend reads and writes as `rls_user`,
  one organization per transaction. The worker and the poller act as the owner across every
  organization. Say which side each new query belongs to.
- **Statuses.** A creative's status moves `pending` → `tagged` | `failed` only once. The poller
  starts one workflow per creative (`tag-<id>`, never reused), and a failure must end in
  `mark_failed`.
