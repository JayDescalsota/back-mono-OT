-- 16_01_branch_app rollback
DROP INDEX IF EXISTS idx_tenant_branches_app_id;
ALTER TABLE tenant_branches ALTER COLUMN app_id DROP DEFAULT;
ALTER TABLE tenant_branches ALTER COLUMN app_id DROP NOT NULL;
ALTER TABLE tenant_branches DROP COLUMN IF EXISTS app_id;
