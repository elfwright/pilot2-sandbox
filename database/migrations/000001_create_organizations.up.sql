-- Organizations are global: every caller may look one up by its external id.
CREATE TABLE organizations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    external_org_id text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- init/00-roles.sql gives rls_user read and write on every new table, which suits tables
-- guarded by row-level security. A global table has no such guard, so the application role
-- only reads it: it looks organizations up, and never writes them or the migration record.
REVOKE INSERT, UPDATE, DELETE ON organizations, schema_migrations FROM rls_user;
