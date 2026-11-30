DROP INDEX IF EXISTS template_definitions_service_idx;

ALTER TABLE template_definitions
    DROP COLUMN IF EXISTS discipline_id,
    DROP COLUMN IF EXISTS appointment_type_id;
