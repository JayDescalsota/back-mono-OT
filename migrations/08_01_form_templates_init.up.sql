CREATE UNIQUE INDEX tenant_branches_id_tenant_uidx
    ON tenant_branches (id, tenant_id);

CREATE TABLE template_definitions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL,
    title TEXT NOT NULL,
    template_type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
    draft_version_id UUID,
    published_version_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID,
    updated_by UUID,
    UNIQUE (id, tenant_id, branch_id),
    FOREIGN KEY (branch_id, tenant_id)
        REFERENCES tenant_branches(id, tenant_id) ON DELETE CASCADE
);

CREATE TABLE template_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id UUID NOT NULL REFERENCES template_definitions(id) ON DELETE CASCADE,
    version INTEGER NOT NULL CHECK (version > 0),
    schema_json JSONB NOT NULL CHECK (jsonb_typeof(schema_json) = 'object'),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    created_by UUID,
    UNIQUE (template_id, version),
    UNIQUE (id, template_id)
);

CREATE UNIQUE INDEX template_one_draft_version
    ON template_versions (template_id)
    WHERE status = 'draft';

ALTER TABLE template_definitions
    ADD CONSTRAINT template_definitions_draft_version_fk
    FOREIGN KEY (draft_version_id, id) REFERENCES template_versions(id, template_id);

ALTER TABLE template_definitions
    ADD CONSTRAINT template_definitions_published_version_fk
    FOREIGN KEY (published_version_id, id) REFERENCES template_versions(id, template_id);

CREATE INDEX template_definitions_branch_updated_idx
    ON template_definitions (tenant_id, branch_id, updated_at DESC);

CREATE TABLE template_submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    template_id UUID NOT NULL,
    template_version_id UUID NOT NULL,
    values_json JSONB NOT NULL CHECK (jsonb_typeof(values_json) = 'object'),
    context_type TEXT,
    context_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID,
    FOREIGN KEY (template_id, tenant_id, branch_id)
        REFERENCES template_definitions(id, tenant_id, branch_id) ON DELETE CASCADE,
    FOREIGN KEY (template_version_id, template_id)
        REFERENCES template_versions(id, template_id) ON DELETE RESTRICT
);

CREATE INDEX template_submissions_branch_template_idx
    ON template_submissions (tenant_id, branch_id, template_id, created_at DESC);
