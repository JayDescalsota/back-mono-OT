-- 15_01_audit_trail
-- Structured audit trail for all GraphQL mutations: who, from where, request + response payloads, and duration.
CREATE TABLE IF NOT EXISTS user_activity_logs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       TEXT,
    branch_id     TEXT,
    app_id        TEXT,
    ip            TEXT        NOT NULL,
    op_name       TEXT        NOT NULL,
    method        TEXT        NOT NULL DEFAULT 'POST /graphql',
    request_body  TEXT,
    response_body TEXT,
    duration_ms   BIGINT      NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status        INT         NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_user_activity_logs_created_at ON user_activity_logs (created_at DESC);
