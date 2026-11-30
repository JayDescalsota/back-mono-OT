ALTER TABLE patients
    ALTER COLUMN date_of_birth TYPE DATE
    USING (date_of_birth AT TIME ZONE 'UTC')::date;
