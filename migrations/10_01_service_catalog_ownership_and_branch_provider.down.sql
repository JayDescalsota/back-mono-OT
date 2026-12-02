-- Roll back to the original global provider defaults. Branch-specific policy
-- is collapsed to the union of roles configured for each service type.
ALTER TABLE booking_appointment_types
    ADD COLUMN IF NOT EXISTS requires_provider BOOLEAN NOT NULL DEFAULT true;

CREATE TABLE IF NOT EXISTS booking_appointment_type_provider_roles (
    appointment_type_id UUID NOT NULL REFERENCES booking_appointment_types(id) ON DELETE CASCADE,
    role_name TEXT NOT NULL,
    PRIMARY KEY (appointment_type_id, role_name)
);

INSERT INTO booking_appointment_type_provider_roles (appointment_type_id, role_name)
SELECT DISTINCT appointment_type_id, role_name
FROM booking_branch_service_provider_roles
ON CONFLICT DO NOTHING;

DROP TABLE IF EXISTS booking_branch_service_provider_roles;
DROP TABLE IF EXISTS booking_branch_service_providers;

DROP INDEX IF EXISTS booking_appointment_types_tenant_code_idx;
DROP INDEX IF EXISTS booking_appointment_types_global_code_idx;

ALTER TABLE booking_appointment_types
    DROP COLUMN IF EXISTS owner_tenant_id;

ALTER TABLE booking_appointment_types
    ADD CONSTRAINT booking_appointment_types_code_key UNIQUE (code);
