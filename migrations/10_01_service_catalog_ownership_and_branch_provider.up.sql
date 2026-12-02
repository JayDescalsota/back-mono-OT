-- Global service catalog entries may also be created for one clinic only.
-- NULL owner_tenant_id means globally shareable; tenant-owned entries are
-- visible to branches in that clinic, but not to other clinics/referrals.
ALTER TABLE booking_appointment_types
    ADD COLUMN IF NOT EXISTS owner_tenant_id UUID;

ALTER TABLE booking_appointment_types
    DROP CONSTRAINT IF EXISTS booking_appointment_types_code_key;

CREATE UNIQUE INDEX IF NOT EXISTS booking_appointment_types_global_code_idx
    ON booking_appointment_types (code)
    WHERE owner_tenant_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS booking_appointment_types_tenant_code_idx
    ON booking_appointment_types (owner_tenant_id, code)
    WHERE owner_tenant_id IS NOT NULL;

-- Provider requirements belong to a branch's offering, not the global
-- catalog: clinics can have different roles for the same service.
CREATE TABLE IF NOT EXISTS booking_branch_service_providers (
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    appointment_type_id UUID NOT NULL REFERENCES booking_appointment_types(id) ON DELETE CASCADE,
    requires_provider BOOLEAN NOT NULL DEFAULT true,
    PRIMARY KEY (branch_id, appointment_type_id)
);

CREATE TABLE IF NOT EXISTS booking_branch_service_provider_roles (
    branch_id UUID NOT NULL,
    appointment_type_id UUID NOT NULL,
    role_name TEXT NOT NULL,
    PRIMARY KEY (branch_id, appointment_type_id, role_name),
    FOREIGN KEY (branch_id, appointment_type_id)
        REFERENCES booking_branch_service_providers (branch_id, appointment_type_id) ON DELETE CASCADE
);

-- Copy the previous catalog-wide rule to each existing branch offering before
-- removing it from the global catalog. Global defaults were therapist-only.
INSERT INTO booking_branch_service_providers (branch_id, appointment_type_id, requires_provider)
SELECT DISTINCT abs.branch_id, abs.appointment_type_id, COALESCE(at.requires_provider, true)
FROM admin_branch_services abs
JOIN booking_appointment_types at ON at.id = abs.appointment_type_id
ON CONFLICT (branch_id, appointment_type_id) DO NOTHING;

INSERT INTO booking_branch_service_provider_roles (branch_id, appointment_type_id, role_name)
SELECT DISTINCT abs.branch_id, abs.appointment_type_id, global_role.role_name
FROM admin_branch_services abs
JOIN booking_appointment_type_provider_roles global_role
  ON global_role.appointment_type_id = abs.appointment_type_id
JOIN tenant_roles tr
  ON tr.branch_id = abs.branch_id
 AND tr.name = global_role.role_name
 AND tr.is_active = true
ON CONFLICT DO NOTHING;

DROP TABLE IF EXISTS booking_appointment_type_provider_roles;

ALTER TABLE booking_appointment_types
    DROP COLUMN IF EXISTS requires_provider;
