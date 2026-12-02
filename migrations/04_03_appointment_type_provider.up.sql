-- Historical migration: initial version put provider rules on the global
-- catalog. 10_01_service_catalog_ownership_and_branch_provider moves these
-- rules to each branch's offering.
ALTER TABLE booking_appointment_types
    ADD COLUMN requires_provider BOOLEAN NOT NULL DEFAULT true;

CREATE TABLE IF NOT EXISTS booking_appointment_type_provider_roles (
    appointment_type_id UUID NOT NULL REFERENCES booking_appointment_types(id) ON DELETE CASCADE,
    role_name TEXT NOT NULL,
    PRIMARY KEY (appointment_type_id, role_name)
);

CREATE INDEX IF NOT EXISTS booking_appointment_type_provider_roles_type_idx
    ON booking_appointment_type_provider_roles (appointment_type_id);

INSERT INTO booking_appointment_type_provider_roles (appointment_type_id, role_name)
SELECT id, 'therapist' FROM booking_appointment_types
ON CONFLICT DO NOTHING;
