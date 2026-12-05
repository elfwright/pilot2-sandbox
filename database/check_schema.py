"""Fail when a table holding organization_id is not protected by row-level security.

Reads information_schema for every table with an organization_id column, pg_class for its
row-level security flags and pg_policies for its policies. Every such table must ENABLE and
FORCE row-level security and carry at least one policy. The backend's rls_user is then bound
by the policy, and FORCE binds a table owner that is an ordinary role too. The worker and the
poller connect as the database owner on purpose, a SUPERUSER or BYPASSRLS role that no policy
binds, because they read and update every organization's creatives.

Also fails when no table has organization_id at all: the migrations did not run.

Usage: DATABASE_URL=postgres://... python database/check_schema.py
"""

import os
import sys

import psycopg

QUERY = """
SELECT c.table_schema, c.table_name, k.relrowsecurity, k.relforcerowsecurity,
       EXISTS (SELECT 1 FROM pg_catalog.pg_policies AS p
               WHERE p.schemaname = c.table_schema AND p.tablename = c.table_name)
FROM information_schema.columns AS c
JOIN pg_catalog.pg_namespace AS n ON n.nspname = c.table_schema
JOIN pg_catalog.pg_class AS k ON k.relnamespace = n.oid AND k.relname = c.table_name
WHERE c.column_name = 'organization_id'
  AND c.table_schema NOT IN ('pg_catalog', 'information_schema')
  AND k.relkind IN ('r', 'p')
ORDER BY c.table_schema, c.table_name
"""


def main() -> int:
    url = os.environ.get("DATABASE_URL")
    if not url:
        print("DATABASE_URL is not set", file=sys.stderr)
        return 2
    with psycopg.connect(url) as conn:
        rows = conn.execute(QUERY).fetchall()
    if not rows:
        print("FAIL no table has organization_id: did the migrations run?")
        return 1
    failures = 0
    for schema, table, enabled, forced, has_policy in rows:
        missing = [
            what
            for what, ok in (
                ("ENABLE ROW LEVEL SECURITY", enabled),
                ("FORCE ROW LEVEL SECURITY", forced),
                ("a policy", has_policy),
            )
            if not ok
        ]
        if missing:
            failures += 1
            print(
                f"FAIL {schema}.{table}: has organization_id but lacks {', '.join(missing)}"
            )
        else:
            print(f"ok   {schema}.{table}")
    print(f"{len(rows)} table(s) with organization_id, {failures} unprotected")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
