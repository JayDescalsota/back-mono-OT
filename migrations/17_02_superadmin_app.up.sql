-- 17_02_superadmin_app
-- Onboards the Super Admin app: apps row, per-app seed blueprints
-- (clinic-web transcribed from the Go seeds, superadmin-web focused
-- on administration), then the superadmin tenant/branch seeded FROM
-- those blueprints, plus the superadmin assignment.

INSERT INTO apps (id, name, display_name, description) VALUES
    ('a0000000-0005-4000-8000-000000000005', 'superadmin-web', 'Super Admin', 'Administration console for super admins')
ON CONFLICT (id) DO NOTHING;

-- Blueprint roles: clinic-web keeps the 7 standard roles.
INSERT INTO tenant_app_roles (app_id, name, description, sort_order)
VALUES
    ('a0000000-0001-4000-8000-000000000001', 'branch_admin', 'Branch administrator with full access', 0),
    ('a0000000-0001-4000-8000-000000000001', 'therapist', 'Occupational therapist', 1),
    ('a0000000-0001-4000-8000-000000000001', 'guardian', 'Patient guardian/parent', 2),
    ('a0000000-0001-4000-8000-000000000001', 'assistant_ot', 'Assistant occupational therapist', 3),
    ('a0000000-0001-4000-8000-000000000001', 'front_desk', 'Front desk staff', 4),
    ('a0000000-0001-4000-8000-000000000001', 'hr_manager', 'HR manager', 5),
    ('a0000000-0001-4000-8000-000000000001', 'executive', 'Executive leadership', 6)
ON CONFLICT (app_id, name) DO NOTHING;

-- Blueprint roles: superadmin-web gets the administration roles only.
INSERT INTO tenant_app_roles (app_id, name, description, sort_order)
VALUES
    ('a0000000-0005-4000-8000-000000000005', 'branch_admin', 'Branch administrator with full access', 0),
    ('a0000000-0005-4000-8000-000000000005', 'executive', 'Executive leadership', 1)
ON CONFLICT (app_id, name) DO NOTHING;

-- Blueprint permissions: clinic-web (transcribed from Go seeds).
INSERT INTO tenant_app_permissions (app_id, resource, action, scope, description)
VALUES
    ('a0000000-0001-4000-8000-000000000001', 'patient', 'read', 'branch', 'View patient records'),
    ('a0000000-0001-4000-8000-000000000001', 'patient', 'write', 'branch', 'Create/edit patient records'),
    ('a0000000-0001-4000-8000-000000000001', 'patient', 'delete', 'branch', 'Delete patient records'),
    ('a0000000-0001-4000-8000-000000000001', 'appointment', 'read', 'own', 'View own appointments'),
    ('a0000000-0001-4000-8000-000000000001', 'appointment', 'read', 'branch', 'View branch appointments'),
    ('a0000000-0001-4000-8000-000000000001', 'appointment', 'write', 'branch', 'Create/edit appointments'),
    ('a0000000-0001-4000-8000-000000000001', 'appointment', 'delete', 'branch', 'Delete appointments'),
    ('a0000000-0001-4000-8000-000000000001', 'soap_note', 'read', 'own', 'View own SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'soap_note', 'read', 'branch', 'View branch SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'soap_note', 'write', 'branch', 'Create/edit SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'soap_note', 'delete', 'branch', 'Delete SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'assessment', 'read', 'own', 'View own assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'assessment', 'write', 'branch', 'Create/edit assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'treatment_plan', 'read', 'own', 'View own treatment plans'),
    ('a0000000-0001-4000-8000-000000000001', 'treatment_plan', 'write', 'branch', 'Create/edit treatment plans'),
    ('a0000000-0001-4000-8000-000000000001', 'goal', 'read', 'own', 'View own progress goals'),
    ('a0000000-0001-4000-8000-000000000001', 'goal', 'write', 'branch', 'Create/edit progress goals'),
    ('a0000000-0001-4000-8000-000000000001', 'employee', 'read', 'branch', 'View employee records'),
    ('a0000000-0001-4000-8000-000000000001', 'employee', 'write', 'tenant', 'Manage employee records'),
    ('a0000000-0001-4000-8000-000000000001', 'billing', 'read', 'branch', 'View billing records'),
    ('a0000000-0001-4000-8000-000000000001', 'billing', 'write', 'tenant', 'Manage billing'),
    ('a0000000-0001-4000-8000-000000000001', 'referral', 'read', 'branch', 'View referral records'),
    ('a0000000-0001-4000-8000-000000000001', 'referral', 'write', 'branch', 'Create/manage referrals'),
    ('a0000000-0001-4000-8000-000000000001', 'message', 'read', 'own', 'View own messages'),
    ('a0000000-0001-4000-8000-000000000001', 'message', 'write', 'own', 'Send messages'),
    ('a0000000-0001-4000-8000-000000000001', 'report', 'read', 'tenant', 'View reports'),
    ('a0000000-0001-4000-8000-000000000001', 'config', 'write', 'tenant', 'Manage tenant configuration'),
    ('a0000000-0001-4000-8000-000000000001', 'dashboard', 'access', 'branch', 'Open dashboard'),
    ('a0000000-0001-4000-8000-000000000001', 'patients', 'access', 'branch', 'Open patient list'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail', 'access', 'branch', 'Open patient detail'),
    ('a0000000-0001-4000-8000-000000000001', 'schedule', 'access', 'branch', 'Open schedule'),
    ('a0000000-0001-4000-8000-000000000001', 'messaging', 'access', 'branch', 'Open messaging'),
    ('a0000000-0001-4000-8000-000000000001', 'billing', 'access', 'branch', 'Open billing'),
    ('a0000000-0001-4000-8000-000000000001', 'referrals', 'access', 'branch', 'Open referrals'),
    ('a0000000-0001-4000-8000-000000000001', 'staff', 'access', 'branch', 'Open staff directory'),
    ('a0000000-0001-4000-8000-000000000001', 'admin', 'access', 'branch', 'Open admin hub'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.branch-settings', 'access', 'branch', 'Manage branch settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.access-management', 'access', 'branch', 'Manage access control'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.user-management', 'access', 'branch', 'Manage users'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.appearance', 'access', 'branch', 'Manage appearance'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.services', 'access', 'branch', 'Manage service offerings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.templates', 'access', 'branch', 'Manage templates'),
    ('a0000000-0001-4000-8000-000000000001', 'settings', 'access', 'branch', 'Open settings'),
    ('a0000000-0001-4000-8000-000000000001', 'dashboard', 'read', 'branch', 'View dashboard'),
    ('a0000000-0001-4000-8000-000000000001', 'patients', 'read', 'branch', 'View patient directory'),
    ('a0000000-0001-4000-8000-000000000001', 'patients', 'write', 'branch', 'Manage patient directory'),
    ('a0000000-0001-4000-8000-000000000001', 'patients', 'delete', 'branch', 'Remove patients'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail', 'read', 'branch', 'View patient details'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail', 'write', 'branch', 'Edit patient details'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail', 'delete', 'branch', 'Remove patient details'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.soap', 'access', 'branch', 'Open SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.soap', 'read', 'branch', 'View SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.soap', 'write', 'branch', 'Edit SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.soap', 'delete', 'branch', 'Remove SOAP notes'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.goals', 'access', 'branch', 'Open goals'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.goals', 'read', 'branch', 'View goals'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.goals', 'write', 'branch', 'Edit goals'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.goals', 'delete', 'branch', 'Remove goals'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.treatment_plan', 'access', 'branch', 'Open treatment plan'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.treatment_plan', 'read', 'branch', 'View treatment plan'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.treatment_plan', 'write', 'branch', 'Edit treatment plan'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.treatment_plan', 'delete', 'branch', 'Remove treatment plan'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.assessments', 'access', 'branch', 'Open assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.assessments', 'read', 'branch', 'View assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.assessments', 'write', 'branch', 'Edit assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'patient-detail.assessments', 'delete', 'branch', 'Remove assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'schedule', 'read', 'branch', 'View schedule'),
    ('a0000000-0001-4000-8000-000000000001', 'schedule', 'write', 'branch', 'Manage schedule'),
    ('a0000000-0001-4000-8000-000000000001', 'schedule', 'delete', 'branch', 'Remove appointments'),
    ('a0000000-0001-4000-8000-000000000001', 'messaging', 'read', 'branch', 'View messages'),
    ('a0000000-0001-4000-8000-000000000001', 'messaging', 'write', 'branch', 'Send messages'),
    ('a0000000-0001-4000-8000-000000000001', 'messaging', 'delete', 'branch', 'Remove messages'),
    ('a0000000-0001-4000-8000-000000000001', 'assessments', 'access', 'branch', 'Open assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'assessments', 'read', 'branch', 'View assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'assessments', 'write', 'branch', 'Edit assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'assessments', 'delete', 'branch', 'Remove assessments'),
    ('a0000000-0001-4000-8000-000000000001', 'billing', 'delete', 'branch', 'Remove billing records'),
    ('a0000000-0001-4000-8000-000000000001', 'referrals', 'read', 'branch', 'View referrals'),
    ('a0000000-0001-4000-8000-000000000001', 'referrals', 'write', 'branch', 'Manage referrals'),
    ('a0000000-0001-4000-8000-000000000001', 'referrals', 'delete', 'branch', 'Remove referrals'),
    ('a0000000-0001-4000-8000-000000000001', 'staff', 'read', 'branch', 'View staff directory'),
    ('a0000000-0001-4000-8000-000000000001', 'staff', 'write', 'branch', 'Manage staff directory'),
    ('a0000000-0001-4000-8000-000000000001', 'staff', 'delete', 'branch', 'Remove staff records'),
    ('a0000000-0001-4000-8000-000000000001', 'admin', 'read', 'branch', 'View admin hub'),
    ('a0000000-0001-4000-8000-000000000001', 'admin', 'write', 'branch', 'Manage admin hub'),
    ('a0000000-0001-4000-8000-000000000001', 'admin', 'delete', 'branch', 'Remove admin resources'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.branch-settings', 'read', 'branch', 'View branch settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.branch-settings', 'write', 'branch', 'Edit branch settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.branch-settings', 'delete', 'branch', 'Remove branch settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.access-management', 'read', 'branch', 'View access management'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.access-management', 'write', 'branch', 'Edit access management'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.access-management', 'delete', 'branch', 'Remove access roles'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.user-management', 'read', 'branch', 'View user management'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.user-management', 'write', 'branch', 'Edit user management'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.user-management', 'delete', 'branch', 'Remove users'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.appearance', 'read', 'branch', 'View appearance settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.appearance', 'write', 'branch', 'Edit appearance settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.appearance', 'delete', 'branch', 'Reset appearance settings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.services', 'read', 'branch', 'View service management'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.services', 'write', 'branch', 'Manage service offerings and prices'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.services', 'delete', 'branch', 'Remove branch service offerings'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.templates', 'read', 'branch', 'View branch templates'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.templates', 'write', 'branch', 'Create and edit branch templates'),
    ('a0000000-0001-4000-8000-000000000001', 'admin.templates', 'delete', 'branch', 'Archive branch templates'),
    ('a0000000-0001-4000-8000-000000000001', 'settings', 'read', 'branch', 'View settings'),
    ('a0000000-0001-4000-8000-000000000001', 'settings', 'write', 'branch', 'Edit settings'),
    ('a0000000-0001-4000-8000-000000000001', 'settings', 'delete', 'branch', 'Reset settings')
ON CONFLICT (app_id, resource, action, scope) DO NOTHING;

-- Blueprint permissions: superadmin-web mirrors the full definition set
-- so every page resource resolves; its small role set stays fully privileged.
INSERT INTO tenant_app_permissions (app_id, resource, action, scope, description)
SELECT 'a0000000-0005-4000-8000-000000000005', resource, action, scope, description FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001'
ON CONFLICT (app_id, resource, action, scope) DO NOTHING;

-- Blueprint role mappings: clinic-web (mirrors rolePermissionRule).
-- branch_admin default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'branch_admin', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001'
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- executive default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'executive', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001'
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- therapist default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'therapist', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001' AND (resource IN ('patient','appointment','soap_note','assessment','treatment_plan','goal') AND action IN ('read','write')) OR (resource = 'assessments' AND action IN ('access','read','write','delete'))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- guardian default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'guardian', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001' AND (resource = 'patient' AND action = 'read') OR (resource = 'assessments' AND action IN ('access','read','write','delete'))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- front_desk default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'front_desk', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001' AND (resource IN ('patient','appointment','billing') AND action IN ('read','write')) OR (resource = 'assessments' AND action IN ('access','read','write','delete'))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- assistant_ot default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'assistant_ot', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001' AND (resource IN ('patient','appointment') AND action IN ('read','write')) OR (resource = 'assessments' AND action IN ('access','read','write','delete'))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- hr_manager default mapping.
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0001-4000-8000-000000000001', 'hr_manager', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0001-4000-8000-000000000001' AND (resource IN ('billing','referral') AND action IN ('read','write')) OR (resource = 'assessments' AND action IN ('access','read','write','delete'))
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
-- Blueprint role mappings: superadmin-web (both admin roles get everything).
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0005-4000-8000-000000000005', 'branch_admin', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0005-4000-8000-000000000005'
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;
INSERT INTO tenant_app_role_permissions (app_id, role_name, resource, action, scope)
SELECT 'a0000000-0005-4000-8000-000000000005', 'executive', resource, action, scope FROM tenant_app_permissions WHERE app_id = 'a0000000-0005-4000-8000-000000000005'
ON CONFLICT (app_id, role_name, resource, action, scope) DO NOTHING;

-- Superadmin tenant + branch (linked to the superadmin-web app).
INSERT INTO tenants (id, name, slug, domain)
VALUES ('a1b2c3d4-0003-4000-8000-000000000003', 'Super Admin', 'super-admin', 'localhost')
ON CONFLICT (id) DO NOTHING;
INSERT INTO tenant_branches (id, tenant_id, name, app_id)
VALUES ('b1b2c3d4-0005-4000-8000-000000000005', 'a1b2c3d4-0003-4000-8000-000000000003', 'Super Admin HQ', 'a0000000-0005-4000-8000-000000000005')
ON CONFLICT (id) DO NOTHING;

-- Seed the superadmin branch FROM its blueprints (the pattern every new branch follows).
INSERT INTO tenant_roles (tenant_id, branch_id, name, description, is_system_role, is_active)
SELECT 'a1b2c3d4-0003-4000-8000-000000000003', 'b1b2c3d4-0005-4000-8000-000000000005', name, description, false, true FROM tenant_app_roles WHERE app_id = 'a0000000-0005-4000-8000-000000000005'
ON CONFLICT DO NOTHING;
INSERT INTO tenant_permissions (tenant_id, branch_id, resource, action, scope, description)
SELECT 'a1b2c3d4-0003-4000-8000-000000000003', 'b1b2c3d4-0005-4000-8000-000000000005', resource, action, scope, description FROM tenant_app_permissions WHERE app_id = 'a0000000-0005-4000-8000-000000000005'
ON CONFLICT DO NOTHING;
INSERT INTO tenant_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM tenant_roles r
JOIN tenant_app_role_permissions b ON b.app_id = 'a0000000-0005-4000-8000-000000000005' AND b.role_name = r.name
JOIN tenant_permissions p ON p.branch_id = r.branch_id AND p.resource = b.resource AND p.action = b.action AND p.scope = b.scope
WHERE r.branch_id = 'b1b2c3d4-0005-4000-8000-000000000005'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Superadmin assignment on the new branch.
INSERT INTO tenant_user_assignments (user_id, branch_id, tenant_id, role_id, assigned_by)
SELECT
    '00000000-0000-0000-0000-000000000001',
    'b1b2c3d4-0005-4000-8000-000000000005',
    'a1b2c3d4-0003-4000-8000-000000000003',
    r.id,
    '00000000-0000-0000-0000-000000000001'
FROM tenant_roles r
WHERE r.branch_id = 'b1b2c3d4-0005-4000-8000-000000000005' AND r.name = 'branch_admin'
ON CONFLICT DO NOTHING;
