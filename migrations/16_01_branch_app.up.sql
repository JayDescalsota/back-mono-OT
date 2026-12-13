-- 16_01_branch_app
-- Link each branch to the apps catalog so clients can group branches
-- under their app type (Clinic, Analytics, Guardian Mobile, ...).
ALTER TABLE tenant_branches ADD COLUMN IF NOT EXISTS app_id UUID REFERENCES apps(id);

-- Backfill by name (never hardcode the seeded UUIDs here).
UPDATE tenant_branches
SET app_id = (SELECT id FROM apps WHERE name = 'clinic-web')
WHERE app_id IS NULL;

ALTER TABLE tenant_branches ALTER COLUMN app_id SET NOT NULL;
ALTER TABLE tenant_branches ALTER COLUMN app_id SET DEFAULT 'a0000000-0001-4000-8000-000000000001';

CREATE INDEX IF NOT EXISTS idx_tenant_branches_app_id ON tenant_branches (app_id);
