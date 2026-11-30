ALTER TABLE tenant_branches
    DROP CONSTRAINT tenant_branches_measurement_system_check;

ALTER TABLE tenant_branches
    DROP COLUMN measurement_system;
