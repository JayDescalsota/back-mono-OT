DROP TABLE IF EXISTS template_submissions;
ALTER TABLE template_definitions
    DROP CONSTRAINT IF EXISTS template_definitions_draft_version_fk,
    DROP CONSTRAINT IF EXISTS template_definitions_published_version_fk;
DROP TABLE IF EXISTS template_versions;
DROP TABLE IF EXISTS template_definitions;
DROP INDEX IF EXISTS tenant_branches_id_tenant_uidx;
