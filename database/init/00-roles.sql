-- The application's role. Row-level security applies to it: it is no superuser and does not
-- hold BYPASSRLS. Its password is a local development value, the same one docker-compose.yaml
-- and the QA run use; a real deployment sets its own.
-- Run as the database owner, the role that later runs the migrations, so the default
-- privileges below cover the tables they create.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rls_user') THEN
        CREATE ROLE rls_user LOGIN PASSWORD 'rls_user_password'
            NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO rls_user;
-- Read and write on every table the migrations create, for tables guarded by row-level
-- security. A migration creating a global table revokes the writes on it, as 000001 does.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO rls_user;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO rls_user;
