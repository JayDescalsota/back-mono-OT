DELETE FROM tenant_role_permissions
WHERE permission_id IN (
    SELECT id FROM tenant_permissions
    WHERE resource = 'admin.templates'
);

DELETE FROM tenant_permissions
WHERE resource = 'admin.templates';

DELETE FROM modules WHERE resource = 'admin.templates';
