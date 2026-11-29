DELETE FROM tenant_role_permissions
WHERE permission_id IN (
    SELECT id FROM tenant_permissions
    WHERE resource = 'admin.services'
);

DELETE FROM tenant_permissions
WHERE resource = 'admin.services';

DELETE FROM modules WHERE resource = 'admin.services';
