CREATE INDEX IF NOT EXISTS idx_tenant_roles_branch_name
    ON tenant_roles (branch_id, name);

CREATE INDEX IF NOT EXISTS idx_tenant_roles_tenant_global_name
    ON tenant_roles (tenant_id, name)
    WHERE branch_id IS NULL;
