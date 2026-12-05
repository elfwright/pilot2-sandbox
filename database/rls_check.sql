-- Run as rls_user, after the database owner has added organizations A (...0a) and B (...0b)
-- and one creative of B's. Errors out unless one organization can neither read nor write
-- another's creatives, and rls_user cannot write organizations. Leaves nothing behind.
BEGIN;
DO $$
BEGIN
    IF (SELECT count(*) FROM creatives) <> 0 THEN
        RAISE EXCEPTION 'creatives visible with no app.organization_id';
    END IF;
    PERFORM set_config('app.organization_id', '00000000-0000-4000-8000-00000000000a', true);
    IF (SELECT count(*) FROM creatives) <> 0 THEN
        RAISE EXCEPTION 'organization A reads organization B''s creative';
    END IF;
    INSERT INTO creatives (organization_id, name) VALUES ('00000000-0000-4000-8000-00000000000a', 'a');
    IF (SELECT count(*) FROM creatives) <> 1 THEN
        RAISE EXCEPTION 'organization A does not read its own creative';
    END IF;
    BEGIN
        INSERT INTO creatives (organization_id, name) VALUES ('00000000-0000-4000-8000-00000000000b', 'b');
        RAISE EXCEPTION 'organization A inserted a creative for organization B';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    BEGIN
        UPDATE organizations SET name = name;
        RAISE EXCEPTION 'rls_user writes organizations';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    RAISE NOTICE 'rls_user: no read or write across organizations';
END
$$;
ROLLBACK;
