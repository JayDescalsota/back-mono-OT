ALTER TABLE patients
    ALTER COLUMN date_of_birth TYPE TIMESTAMPTZ
    USING (date_of_birth::timestamp AT TIME ZONE 'UTC');
