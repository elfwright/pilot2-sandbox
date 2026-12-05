# Acceptance

- **Check against the running stack.** Use the stack from `.forge/qa.md` for any criterion about
  behavior. The API under test tokens and the UI at `http://127.0.0.1:5173` are both in reach.
  Clerk mode is not, since it needs a real Clerk instance.
- **Tagging.** Judge a tagging criterion by the creative's settled state. Read it from
  `GET /v1/creatives/{id}` or `psql -c "SELECT status, tag, error FROM creatives"`, after the
  poller has had a few seconds. A stand-in login creative ending `failed` because `TAGGER_URL` is
  unreachable is expected here.
- **Organizations.** For any criterion touching creatives, check isolation with a second
  organization's test token as well as the acting one.
- **Contract.** For a contract change, check that the response shapes match `api/openapi.yaml`
  and that the regenerated clients were committed. The codegen gate step fails otherwise.
- **Schema.** For a schema change, check that `check_schema.py` passes and that `migrate down`
  then `up` again succeeds on the scratch database.
