-- Explicit branch currency. Amounts are stored in minor units and formatted
-- with this code; currency is no longer inferred from the branch timezone.
ALTER TABLE tenant_branches
    ADD COLUMN IF NOT EXISTS currency TEXT NOT NULL DEFAULT 'PHP';
