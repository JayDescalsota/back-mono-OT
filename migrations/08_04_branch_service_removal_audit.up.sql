CREATE TABLE admin_branch_service_removal_audit (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    removed_service_id UUID NOT NULL,
    appointment_type_id UUID NOT NULL,
    discipline_id UUID,
    price_centavos INTEGER NOT NULL,
    is_offered BOOLEAN NOT NULL,
    reason TEXT NOT NULL CHECK (length(btrim(reason)) > 0 AND length(reason) <= 500),
    removed_by UUID NOT NULL,
    removed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_admin_branch_service_removal_audit_branch_removed_at
    ON admin_branch_service_removal_audit (tenant_id, branch_id, removed_at DESC);
