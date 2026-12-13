-- 17_02_superadmin_app rollback
-- Removes the superadmin branch seeding, tenant, app row, and blueprints.
-- Branches created from these blueprints afterwards keep their own copies.
DELETE FROM tenant_user_assignments
WHERE branch_id = 'b1b2c3d4-0005-4000-8000-000000000005'
  AND user_id = '00000000-0000-0000-0000-000000000001';
DELETE FROM tenant_role_permissions
WHERE role_id IN (SELECT id FROM tenant_roles WHERE branch_id = 'b1b2c3d4-0005-4000-8000-000000000005');
DELETE FROM tenant_permissions WHERE branch_id = 'b1b2c3d4-0005-4000-8000-000000000005';
DELETE FROM tenant_roles WHERE branch_id = 'b1b2c3d4-0005-4000-8000-000000000005';
DELETE FROM tenant_branches WHERE id = 'b1b2c3d4-0005-4000-8000-000000000005';
DELETE FROM tenants WHERE id = 'a1b2c3d4-0003-4000-8000-000000000003';
DELETE FROM tenant_app_role_permissions WHERE app_id IN (
    'a0000000-0001-4000-8000-000000000001', 'a0000000-0005-4000-8000-000000000005');
DELETE FROM tenant_app_permissions WHERE app_id IN (
    'a0000000-0001-4000-8000-000000000001', 'a0000000-0005-4000-8000-000000000005');
DELETE FROM tenant_app_roles WHERE app_id IN (
    'a0000000-0001-4000-8000-000000000001', 'a0000000-0005-4000-8000-000000000005');
DELETE FROM apps WHERE id = 'a0000000-0005-4000-8000-000000000005';
