-- Saved answers must never change when a template is edited later.
-- Submissions now carry their own copy of the form layout and template title
-- instead of relying on the (mutable) template definition row.
ALTER TABLE template_submissions ADD COLUMN template_title TEXT;
ALTER TABLE template_submissions ADD COLUMN schema_json JSONB;

UPDATE template_submissions s
SET template_title = d.title,
    schema_json = v.schema_json
FROM template_definitions d, template_versions v
WHERE d.id = s.template_id
  AND v.id = s.template_version_id;

ALTER TABLE template_submissions ALTER COLUMN template_title SET NOT NULL;
ALTER TABLE template_submissions ALTER COLUMN schema_json SET NOT NULL;
ALTER TABLE template_submissions
    ADD CONSTRAINT template_submissions_schema_object
    CHECK (jsonb_typeof(schema_json) = 'object');

-- Published layouts are frozen. Draft versions stay editable in place, but a
-- published version can never be rewritten once answers point at it.
CREATE OR REPLACE FUNCTION template_versions_freeze_published()
RETURNS trigger AS $$
BEGIN
    IF OLD.status = 'published' THEN
        IF NEW.schema_json IS DISTINCT FROM OLD.schema_json THEN
            RAISE EXCEPTION 'published template versions cannot be edited';
        END IF;
        IF NEW.status <> 'published' THEN
            RAISE EXCEPTION 'published template versions cannot change status';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER template_versions_freeze_published_trigger
    BEFORE UPDATE ON template_versions
    FOR EACH ROW
    EXECUTE FUNCTION template_versions_freeze_published();
