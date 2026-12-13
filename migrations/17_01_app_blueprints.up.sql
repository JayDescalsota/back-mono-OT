-- 17_01_app_blueprints
-- Per-app seed blueprints: the default roles, permission definitions, and
-- role->permission mappings a new branch receives. SeedBranchDefaults reads
-- these by the branch's app_id, so onboarding a new app is a data task
-- (add rows here) rather than a code change.
CREATE TABLE IF NOT EXISTS tenant_app_roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id      UUID NOT NULL REFERENCES apps(id),
    name        TEXT NOT NULL,
    description TEXT,
    sort_order  INT  NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (app_id, name)
);

CREATE TABLE IF NOT EXISTS tenant_app_permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id      UUID NOT NULL REFERENCES apps(id),
    resource    TEXT NOT NULL,
    action      TEXT NOT NULL,
    scope       TEXT NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (app_id, resource, action, scope)
);

CREATE TABLE IF NOT EXISTS tenant_app_role_permissions (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    app_id     UUID NOT NULL REFERENCES apps(id),
    role_name  TEXT NOT NULL,
    resource   TEXT NOT NULL,
    action     TEXT NOT NULL,
    scope      TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (app_id, role_name, resource, action, scope)
);

CREATE INDEX IF NOT EXISTS idx_tenant_app_roles_app ON tenant_app_roles (app_id);
CREATE INDEX IF NOT EXISTS idx_tenant_app_permissions_app ON tenant_app_permissions (app_id);
CREATE INDEX IF NOT EXISTS idx_tenant_app_role_permissions_app ON tenant_app_role_permissions (app_id);
