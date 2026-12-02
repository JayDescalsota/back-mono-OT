DROP TABLE IF EXISTS booking_appointment_type_provider_roles;

ALTER TABLE booking_appointment_types
    DROP COLUMN IF EXISTS requires_provider;
