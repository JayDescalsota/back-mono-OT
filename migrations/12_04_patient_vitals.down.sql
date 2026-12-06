-- The metric normalisation is lossy (the original unit is not kept), so the
-- patient height/weight values are not restored.
DROP INDEX IF EXISTS patient_vitals_patient_recorded_idx;
DROP TABLE IF EXISTS patient_vitals;
