CREATE TABLE mcp_connections (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    family_id BIGINT NOT NULL,
    label TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('read', 'review', 'auto')),
    source TEXT NOT NULL DEFAULT '',
    wallet_id BIGINT,
    token_hash BYTEA NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    CHECK ((mode = 'read' AND wallet_id IS NULL AND source = '') OR
           (mode <> 'read' AND wallet_id IS NOT NULL AND source <> '')),
    FOREIGN KEY (user_id, family_id) REFERENCES user_spaces (user_id, family_id) ON DELETE CASCADE
);
CREATE INDEX mcp_connections_member_idx ON mcp_connections (user_id, family_id);

CREATE TABLE mcp_imports (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    family_id BIGINT NOT NULL,
    source TEXT NOT NULL,
    external_id TEXT NOT NULL,
    wallet_id BIGINT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'posted', 'rejected')),
    transaction_id BIGINT,
    UNIQUE (family_id, source, external_id),
    FOREIGN KEY (user_id, family_id) REFERENCES user_spaces (user_id, family_id) ON DELETE CASCADE
);
CREATE INDEX mcp_imports_pending_idx ON mcp_imports (user_id, family_id, id) WHERE status = 'pending';
