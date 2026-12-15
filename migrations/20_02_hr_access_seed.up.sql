-- 20_02_hr_access_seed
-- Seed HR access so a fresh backend works out of the box (and repair it on
-- any database missing it): per-branch HR roles + permission definitions +
-- default grants — the SQL equivalent of the SeedBranchDefaults gap-fill —
-- plus Maria Santos' HR enrollment and hr_admin assignment on Branch A1.
-- Why this exists: the enrollment and hr_admin grant were previously done by
-- hand through the API, so a backend reset locked Maria out of HR again.
-- Idempotent: every statement skips rows that already exist, so re-running
-- never wipes custom access setups.
-- Up-only (no .down.sql): rolling back seed/access rows could destroy live
-- data created after the seed ran.

BEGIN;

-- 1. HR blueprint roles on every branch with an active HR link, where the
-- branch has no role of that name yet (mirrors seedAppDefaults step 1).
-- Notably the clinic hr_manager keeps its own branch-editable role: the
-- NOT EXISTS below leaves it in place and step 3 backfills HR grants onto
-- it additively.
INSERT INTO tenant_roles (tenant_id, branch_id, name, description, is_system_role, is_active)
SELECT b.tenant_id, b.id, br.name, br.description, br.is_system_role, true
FROM tenant_branches b
JOIN tenant_branch_apps l ON l.branch_id = b.id AND l.is_active AND l.app_id = 'a0000000-0006-4000-8000-000000000006'
JOIN tenant_app_roles br ON br.app_id = 'a0000000-0006-4000-8000-000000000006'
WHERE NOT EXISTS (
    SELECT 1 FROM tenant_roles r WHERE r.branch_id = b.id AND r.name = br.name
)
ON CONFLICT DO NOTHING;

-- 2. HR permission definitions on the same branches (step 2).
INSERT INTO tenant_permissions (tenant_id, branch_id, resource, action, scope, description)
SELECT b.tenant_id, b.id, bp.resource, bp.action, bp.scope, bp.description
FROM tenant_branches b
JOIN tenant_branch_apps l ON l.branch_id = b.id AND l.is_active AND l.app_id = 'a0000000-0006-4000-8000-000000000006'
JOIN tenant_app_permissions bp ON bp.app_id = 'a0000000-0006-4000-8000-000000000006'
WHERE NOT EXISTS (
    SELECT 1 FROM tenant_permissions p
    WHERE p.branch_id = b.id
      AND p.resource = bp.resource AND p.action = bp.action AND p.scope = bp.scope
)
ON CONFLICT DO NOTHING;

-- 3. Default HR grants, additively, only onto blueprint roles that carry no
-- HR grant yet (step 3). Roles already holding an HR grant are skipped to
-- preserve custom setups; the clinic hr_manager (same name as the HR
-- blueprint role) receives the HR grants without losing its clinic ones.
INSERT INTO tenant_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM tenant_roles r
JOIN tenant_branches b ON b.id = r.branch_id
JOIN tenant_branch_apps l ON l.branch_id = b.id AND l.is_active AND l.app_id = 'a0000000-0006-4000-8000-000000000006'
JOIN tenant_app_role_permissions g ON g.app_id = 'a0000000-0006-4000-8000-000000000006' AND g.role_name = r.name
JOIN tenant_permissions p ON p.branch_id = r.branch_id
    AND p.resource = g.resource AND p.action = g.action AND p.scope = g.scope
WHERE NOT EXISTS (
    SELECT 1
    FROM tenant_role_permissions rp
    JOIN tenant_permissions cur ON cur.id = rp.permission_id
    JOIN tenant_app_permissions bp ON bp.app_id = 'a0000000-0006-4000-8000-000000000006'
        AND bp.resource = cur.resource AND bp.action = cur.action AND bp.scope = cur.scope
    WHERE rp.role_id = r.id
)
ON CONFLICT DO NOTHING;

-- 4. Maria Santos: HR enrollment on Branch A1 (mirrors upsertHRStaffProfile).
INSERT INTO hr_staff_profiles (tenant_id, branch_id, user_id, job_title, employment_type, hire_date, status)
VALUES ('a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000002', 'Clinic Administrator', 'full-time', '2026-01-05', 'active')
ON CONFLICT (tenant_id, branch_id, user_id) DO NOTHING;

-- 5. Maria Santos: hr_admin on Branch A1. Assignments are multi-role (one
-- row per role), so her clinic branch_admin is untouched.
INSERT INTO tenant_user_assignments (user_id, branch_id, tenant_id, role_id, assigned_by)
SELECT '00000000-0000-0000-0000-000000000002', 'b1b2c3d4-0001-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', r.id, '00000000-0000-0000-0000-000000000002'
FROM tenant_roles r
WHERE r.branch_id = 'b1b2c3d4-0001-4000-8000-000000000001' AND r.name = 'hr_admin' AND r.is_active
ON CONFLICT DO NOTHING;

COMMIT;
