-- 20_01_hr_platform
-- Consolidated HR-platform rollout. Squashes the eight migrations that
-- shipped the multi-app + HR feature stream:
--   18_01_branch_apps, 18_02_hr_blueprints, 18_03_hr_system_roles,
--   19_01_hr_init, 19_02_hr_attendance, 19_03_hr_text_dates,
--   19_04_hr_payroll, 19_05_multi_role_assignments
-- Idempotent: every statement is a no-op on databases that already ran the
-- originals (IF NOT EXISTS / ON CONFLICT / existence guards), and builds
-- the full state from scratch on fresh databases. Sections stay in the
-- original apply order. Wrapped in a transaction: all or nothing.

BEGIN;
-- ============================================================
-- Squashed from: 18_01_branch_apps.up.sql
-- ============================================================
-- 18_01_branch_apps
-- Let one branch host multiple apps (Clinic + HR on the same location).
-- tenant_branches.app_id stays as the primary/default; this link table is
-- the source of truth for "which apps are enabled on this branch".

CREATE TABLE IF NOT EXISTS tenant_branch_apps (
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    app_id    UUID NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    is_primary BOOLEAN NOT NULL DEFAULT false,
    is_active  BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (branch_id, app_id)
);

CREATE INDEX IF NOT EXISTS idx_tenant_branch_apps_app ON tenant_branch_apps (app_id);

-- Backfill: every branch keeps its current app as its primary link.
INSERT INTO tenant_branch_apps (branch_id, app_id, is_primary, is_active)
SELECT id, app_id, true, is_active FROM tenant_branches
ON CONFLICT (branch_id, app_id) DO NOTHING;

-- HR app catalog row. Blueprints (roles/permissions) ship with the HR
-- domain migration; this row only makes the app linkable.
INSERT INTO apps (id, name, display_name, description) VALUES
    ('a0000000-0006-4000-8000-000000000006', 'hr-web', 'HR', 'HR web application: staff, attendance, payroll')
ON CONFLICT (id) DO NOTHING;

-- Invariant: every branch always has the HR app. Enable it (non-primary)
-- wherever it is missing, mirroring the branch's own active flag.
INSERT INTO tenant_branch_apps (branch_id, app_id, is_primary, is_active)
SELECT b.id, 'a0000000-0006-4000-8000-000000000006', false, b.is_active
FROM tenant_branches b
ON CONFLICT (branch_id, app_id) DO NOTHING;

-- ============================================================
-- Squashed from: 18_02_hr_blueprints.up.sql
-- ============================================================
-- 18_02_hr_blueprints
-- HR app seed blueprints: platform HR roles (system roles — branch admins
-- cannot edit them, only super-admins), HR permission definitions, default
-- role→permission grants, and the HR page modules for access management.
-- Branch-level rows are created by SeedBranchDefaults per enabled app.

-- Blueprint roles: namespaced hr_* so they never collide with clinic roles.
INSERT INTO tenant_app_roles (app_id, name, description, sort_order)
VALUES
    ('a0000000-0006-4000-8000-000000000006', 'hr_admin', 'HR administrator with full HR control', 0),
    ('a0000000-0006-4000-8000-000000000006', 'hr_manager', 'Manages staff records, shifts and attendance', 1),
    ('a0000000-0006-4000-8000-000000000006', 'payroll_officer', 'Runs payroll and manages payslips', 2)
ON CONFLICT (app_id, name) DO NOTHING;

-- Blueprint permissions for the HR app.
INSERT INTO tenant_app_permissions (app_id, resource, action, scope, description)
VALUES
    ('a0000000-0006-4000-8000-000000000006', 'hr', 'access', 'branch', 'Open HR hub'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.staff', 'access', 'branch', 'Open staff records'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.staff', 'read', 'branch', 'View staff records'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.staff', 'write', 'branch', 'Create/edit staff records'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.staff', 'delete', 'branch', 'Remove staff records'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.attendance', 'access', 'branch', 'Open attendance'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.attendance', 'read', 'branch', 'View attendance records'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.attendance', 'write', 'branch', 'Record/edit attendance'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.shifts', 'access', 'branch', 'Open shift planning'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.shifts', 'read', 'branch', 'View shifts'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.shifts', 'write', 'branch', 'Create/edit shifts'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.payroll', 'access', 'branch', 'Open payroll'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.payroll', 'read', 'branch', 'View payroll runs and payslips'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.payroll', 'write', 'branch', 'Run payroll and manage payslips'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.reports', 'access', 'branch', 'Open HR reports'),
    ('a0000000-0006-4000-8000-000000000006', 'hr.reports', 'read', 'branch', 'View HR reports')
ON CONFLICT (app_id, resource, action, scope) DO NOTHING;

-- Default grants: hr_admin gets everything.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0006-4000-8000-000000000006', 'hr_admin', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0006-4000-8000-000000000006'
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;

-- hr_manager: staff + attendance + shifts fully, payroll/reports read-only.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0006-4000-8000-000000000006', 'hr_manager', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0006-4000-8000-000000000006' AND (resource IN ('hr','hr.staff','hr.attendance','hr.shifts') OR (resource IN ('hr.payroll','hr.reports') AND action IN ('access','read')))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;

-- payroll_officer: payroll fully, staff/attendance/shifts/reports read-only.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0006-4000-8000-000000000006', 'payroll_officer', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0006-4000-8000-000000000006' AND (resource IN ('hr','hr.payroll') OR (resource IN ('hr.staff','hr.attendance','hr.shifts','hr.reports') AND action IN ('access','read')))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;

-- HR page modules for the access-management UI.
INSERT INTO modules (resource, label, parent_resource, sort_order, max_level) VALUES
    ('hr', 'HR', NULL, 200, NULL),
    ('hr.staff', 'Staff', 'hr', 210, NULL),
    ('hr.attendance', 'Attendance', 'hr', 220, NULL),
    ('hr.shifts', 'Shifts', 'hr', 230, NULL),
    ('hr.payroll', 'Payroll', 'hr', 240, NULL),
    ('hr.reports', 'Reports', 'hr', 250, NULL)
ON CONFLICT (resource) DO NOTHING;

-- ============================================================
-- Squashed from: 18_03_hr_system_roles.up.sql
-- ============================================================
-- 18_03_hr_system_roles
-- Blueprint roles can be flagged as system roles: branch copies stamped
-- from a system blueprint ignore branch-admin edits (super-admins only).
-- HR blueprint roles are system roles by definition.

ALTER TABLE tenant_app_roles ADD COLUMN IF NOT EXISTS is_system_role BOOLEAN NOT NULL DEFAULT false;

UPDATE tenant_app_roles SET is_system_role = true
WHERE app_id = 'a0000000-0006-4000-8000-000000000006'
  AND name IN ('hr_admin', 'hr_manager', 'payroll_officer');

-- Backfill branch rows seeded before the blueprint flag existed. hr_admin
-- and payroll_officer exist ONLY via the HR blueprint, so the name match
-- is unambiguous. (hr_manager also exists in the clinic blueprint and is
-- deliberately left branch-editable — see docs/hr-app.md.)
UPDATE tenant_roles SET is_system_role = true
WHERE name IN ('hr_admin', 'payroll_officer');

-- ============================================================
-- Squashed from: 19_01_hr_init.up.sql
-- ============================================================
-- 19_01_hr_init
-- HR domain core: employment profiles. One row per (tenant, branch, user):
-- the HR roster. Identity stays in users + assignments; this table owns
-- employment facts only.

CREATE TABLE IF NOT EXISTS hr_staff_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    employee_no TEXT,
    job_title TEXT,
    employment_type TEXT NOT NULL DEFAULT 'full-time',
    hire_date TEXT,
    termination_date TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'on_leave', 'terminated')),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    updated_by UUID,
    created_action TEXT NOT NULL DEFAULT '',
    updated_action TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, branch_id, user_id),
    UNIQUE (tenant_id, employee_no)
);

CREATE INDEX IF NOT EXISTS idx_hr_staff_profiles_branch ON hr_staff_profiles (tenant_id, branch_id);
CREATE INDEX IF NOT EXISTS idx_hr_staff_profiles_user ON hr_staff_profiles (user_id);
CREATE INDEX IF NOT EXISTS idx_hr_staff_profiles_status ON hr_staff_profiles (tenant_id, branch_id, status);

-- ============================================================
-- Squashed from: 19_02_hr_attendance.up.sql
-- ============================================================
-- 19_02_hr_attendance
-- Shift-based attendance. Shifts define expected windows (including
-- overnight spans where end_time <= start_time); assignments bind staff to
-- shifts over date ranges; records capture actuals with lateness/undertime/
-- overtime derived at read/compute time; exceptions cover absences, leaves
-- and corrections through a request → approve flow.

CREATE TABLE IF NOT EXISTS hr_shifts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    start_time TEXT NOT NULL,
    end_time TEXT NOT NULL,
    grace_minutes INTEGER NOT NULL DEFAULT 0,
    rest_days TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    updated_by UUID,
    created_action TEXT NOT NULL DEFAULT '',
    updated_action TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, branch_id, name)
);

CREATE TABLE IF NOT EXISTS hr_shift_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    shift_id UUID NOT NULL REFERENCES hr_shifts(id) ON DELETE CASCADE,
    effective_from DATE NOT NULL,
    effective_to DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, branch_id, user_id, shift_id, effective_from)
);

CREATE TABLE IF NOT EXISTS hr_attendance_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    work_date DATE NOT NULL,
    shift_id UUID REFERENCES hr_shifts(id) ON DELETE SET NULL,
    clock_in TIMESTAMPTZ,
    clock_out TIMESTAMPTZ,
    source TEXT NOT NULL DEFAULT 'manual',
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    updated_by UUID,
    created_action TEXT NOT NULL DEFAULT '',
    updated_action TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, branch_id, user_id, work_date)
);

CREATE TABLE IF NOT EXISTS hr_attendance_exceptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    work_date DATE NOT NULL,
    kind TEXT NOT NULL DEFAULT 'absence' CHECK (kind IN ('absence', 'leave', 'correction', 'overtime')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reason TEXT,
    decided_by UUID,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    UNIQUE (tenant_id, branch_id, user_id, work_date, kind)
);

CREATE INDEX IF NOT EXISTS idx_hr_shifts_branch ON hr_shifts (tenant_id, branch_id);
CREATE INDEX IF NOT EXISTS idx_hr_shift_assignments_user ON hr_shift_assignments (tenant_id, branch_id, user_id);
CREATE INDEX IF NOT EXISTS idx_hr_attendance_records_day ON hr_attendance_records (tenant_id, branch_id, work_date);
CREATE INDEX IF NOT EXISTS idx_hr_attendance_exceptions_day ON hr_attendance_exceptions (tenant_id, branch_id, work_date, status);

-- ============================================================
-- Squashed from: 19_03_hr_text_dates.up.sql
-- ============================================================
-- 19_03_hr_text_dates (guarded: only converts columns that are not TEXT yet)
-- Attendance models use *string for YYYY-MM-DD values (consistent with the
-- rest of the schema, which is string-typed). DATE columns do not scan into
-- Go strings, so store these as TEXT and validate the format in the service.

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'hr_shift_assignments'
          AND column_name = 'effective_from' AND data_type <> 'text'
    ) THEN
        ALTER TABLE hr_shift_assignments ALTER COLUMN effective_from TYPE TEXT;
    END IF;
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'hr_shift_assignments'
          AND column_name = 'effective_to' AND data_type <> 'text'
    ) THEN
        ALTER TABLE hr_shift_assignments ALTER COLUMN effective_to TYPE TEXT;
    END IF;
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'hr_attendance_records'
          AND column_name = 'work_date' AND data_type <> 'text'
    ) THEN
        ALTER TABLE hr_attendance_records ALTER COLUMN work_date TYPE TEXT;
    END IF;
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'hr_attendance_exceptions'
          AND column_name = 'work_date' AND data_type <> 'text'
    ) THEN
        ALTER TABLE hr_attendance_exceptions ALTER COLUMN work_date TYPE TEXT;
    END IF;
END $$;

-- ============================================================
-- Squashed from: 19_04_hr_payroll.up.sql
-- ============================================================
-- 19_04_hr_payroll
-- Computed payroll. Salary structures define the pay basis per person;
-- payroll runs snapshot a period and lock on approval; payslips carry the
-- computed breakdown (line_items) so history never changes when inputs do.

CREATE TABLE IF NOT EXISTS hr_salary_structures (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    base_rate NUMERIC(14,2) NOT NULL DEFAULT 0,
    rate_type TEXT NOT NULL DEFAULT 'monthly' CHECK (rate_type IN ('monthly', 'hourly', 'daily')),
    allowances JSONB NOT NULL DEFAULT '[]',
    deductions JSONB NOT NULL DEFAULT '[]',
    tax_rate NUMERIC(5,4) NOT NULL DEFAULT 0,
    effective_from TEXT NOT NULL,
    effective_to TEXT,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by UUID,
    updated_by UUID,
    created_action TEXT NOT NULL DEFAULT '',
    updated_action TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, branch_id, user_id, effective_from)
);

CREATE TABLE IF NOT EXISTS hr_payroll_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    period_start TEXT NOT NULL,
    period_end TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'review', 'approved', 'locked')),
    computed_by UUID,
    approved_by UUID,
    locked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_action TEXT NOT NULL DEFAULT '',
    updated_action TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, branch_id, period_start, period_end)
);

CREATE TABLE IF NOT EXISTS hr_payslips (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL REFERENCES hr_payroll_runs(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    gross NUMERIC(14,2) NOT NULL DEFAULT 0,
    deductions_total NUMERIC(14,2) NOT NULL DEFAULT 0,
    tax NUMERIC(14,2) NOT NULL DEFAULT 0,
    net NUMERIC(14,2) NOT NULL DEFAULT 0,
    regular_hours NUMERIC(10,2) NOT NULL DEFAULT 0,
    overtime_hours NUMERIC(10,2) NOT NULL DEFAULT 0,
    days_credited INTEGER NOT NULL DEFAULT 0,
    line_items JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (run_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_hr_salary_user ON hr_salary_structures (tenant_id, branch_id, user_id);
CREATE INDEX IF NOT EXISTS idx_hr_payroll_runs_branch ON hr_payroll_runs (tenant_id, branch_id);
CREATE INDEX IF NOT EXISTS idx_hr_payslips_run ON hr_payslips (run_id);

-- ============================================================
-- Squashed from: 19_05_multi_role_assignments.up.sql
-- ============================================================
-- 19_05_multi_role_assignments
-- One user can now hold several roles on the same branch (e.g. a clinic
-- branch_admin who is also the branch hr_admin). The old uniqueness rule
-- (one role per user per branch) silently overwrote the previous role on
-- every new assignment; the new rule keys on the role as well.

ALTER TABLE tenant_user_assignments
    DROP CONSTRAINT IF EXISTS tenant_user_assignments_user_id_branch_id_tenant_id_key;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'tenant_user_assignments_user_branch_tenant_role_key'
    ) THEN
        ALTER TABLE tenant_user_assignments
            ADD CONSTRAINT tenant_user_assignments_user_branch_tenant_role_key
            UNIQUE (user_id, branch_id, tenant_id, role_id);
    END IF;
END $$;

COMMIT;
