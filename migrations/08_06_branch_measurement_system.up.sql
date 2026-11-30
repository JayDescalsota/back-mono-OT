ALTER TABLE tenant_branches
    ADD COLUMN measurement_system TEXT NOT NULL DEFAULT 'metric'
    CHECK (measurement_system IN ('metric', 'imperial'));
