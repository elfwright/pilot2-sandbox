CREATE TABLE creatives (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'tagged', 'failed')),
    tag text,
    error text,
    -- Set for a creative a test user added: its tagging call goes to the mock client.
    is_test_user boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX creatives_organization_created_idx ON creatives (organization_id, created_at DESC);
CREATE INDEX creatives_pending_idx ON creatives (created_at) WHERE status = 'pending';

-- Each request sets app.organization_id for its transaction. Unset, it matches no row.
ALTER TABLE creatives ENABLE ROW LEVEL SECURITY;
ALTER TABLE creatives FORCE ROW LEVEL SECURITY;
CREATE POLICY creatives_organization_isolation ON creatives
    USING (organization_id = NULLIF(current_setting('app.organization_id', true), '')::uuid)
    WITH CHECK (organization_id = NULLIF(current_setting('app.organization_id', true), '')::uuid);
