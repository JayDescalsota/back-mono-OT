DROP TRIGGER IF EXISTS template_versions_freeze_published_trigger ON template_versions;
DROP FUNCTION IF EXISTS template_versions_freeze_published();

ALTER TABLE template_submissions DROP CONSTRAINT IF EXISTS template_submissions_schema_object;
ALTER TABLE template_submissions DROP COLUMN IF EXISTS schema_json;
ALTER TABLE template_submissions DROP COLUMN IF EXISTS template_title;
