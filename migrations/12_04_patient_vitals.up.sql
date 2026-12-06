-- Patient vitals: one row per reading, keyed by what was measured. Storing
-- the type as data keeps the table open to temperature, blood pressure, pulse
-- and anything added later without another migration. The patients row keeps
-- the latest height/weight so existing screens stay simple. Readings can be
-- corrected after the fact, hence the updated_* audit columns.
CREATE TABLE IF NOT EXISTS patient_vitals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    branch_id UUID NOT NULL,
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    value TEXT NOT NULL,
    unit TEXT NOT NULL DEFAULT '',
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID,
    updated_at TIMESTAMPTZ,
    updated_by UUID
);

CREATE INDEX IF NOT EXISTS patient_vitals_patient_recorded_idx
    ON patient_vitals (patient_id, recorded_at DESC);

-- Metric is the storage unit for every measurement: the API converts whatever
-- unit a client sends, so rows written before that change are brought in line.
UPDATE patient_vitals
SET value = trim_scale(round((value::numeric * 0.45359237)::numeric, 2))::text,
    unit  = 'kg'
WHERE unit IN ('lb', 'lbs')
  AND value ~ '^[0-9]+(\.[0-9]+)?$';

UPDATE patient_vitals
SET value = trim_scale(round((split_part(value, '''', 1)::numeric * 30.48
             + coalesce(nullif(split_part(value, '''', 2), '')::numeric, 0) * 2.54)::numeric, 2))::text,
    unit  = 'cm'
WHERE unit IN ('ft''in', 'ft')
  AND value ~ '^[0-9]+\s*''\s*[0-9]{1,2}$';

UPDATE patient_vitals
SET value = trim_scale(round((value::numeric * 2.54)::numeric, 2))::text,
    unit  = 'cm'
WHERE unit = 'in'
  AND value ~ '^[0-9]+(\.[0-9]+)?$';

UPDATE patient_vitals
SET value = trim_scale(round(((value::numeric - 32) * 5 / 9)::numeric, 1))::text,
    unit  = '°C'
WHERE lower(unit) IN ('f', '°f', 'fahrenheit')
  AND value ~ '^-?[0-9]+(\.[0-9]+)?$';

UPDATE patients
SET weight = trim_scale(round((split_part(btrim(weight), ' ', 1)::numeric * 0.45359237)::numeric, 2))::text || ' kg'
WHERE weight ~* '^[0-9]+(\.[0-9]+)?\s*(lb|lbs)$';

UPDATE patients
SET height = trim_scale(round((split_part(btrim(height), ' ', 1)::numeric * 2.54)::numeric, 2))::text || ' cm'
WHERE height ~* '^[0-9]+(\.[0-9]+)?\s*in$';

UPDATE patients
SET height = trim_scale(round((split_part(btrim(height), '''', 1)::numeric * 30.48
             + coalesce(nullif(replace(split_part(btrim(height), '''', 2), '"', ''), '')::numeric, 0) * 2.54)::numeric, 2))::text || ' cm'
WHERE height ~ '^[0-9]+\s*''\s*[0-9]{1,2}\s*"?$';
