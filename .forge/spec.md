# Spec

- **Endpoints.** State behavior through the API in `api/openapi.yaml`: `GET /healthz`,
  `POST /v1/session`, `GET`/`POST /v1/creatives`, `GET /v1/creatives/{id}`. Give status codes
  and the `ErrorResponse` body for failures. Name the UI by its visible labels: "Username",
  "Password", "Sign in", "Creative name", "Add", "Sign out".
- **Organization scope.** Every criterion about creatives says which organization acts. Add one
  stating that another organization's creative is neither listed nor readable (404).
- **Auth mode.** Say which auth mode a criterion holds under. `standin` and test tokens exist only
  with `ENV_TYPE=local`, and `clerk` needs a real Clerk instance. Criteria QA can check run under
  `standin` or with test tokens.
- **Tagging outcomes.** Describe tagging by the creative's final `status`, `tag` and `error`. Do
  not use timings. Test-user creatives are tagged by the mock (`orchestrator/mock_results.json`);
  others call `TAGGER_URL`.
- **Contract changes.** When a change alters the contract, the spec names the fields and their
  JSON names and types. The generated clients follow from them.
