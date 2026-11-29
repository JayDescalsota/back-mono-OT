INSERT INTO modules (resource, label, parent_resource, sort_order, max_level)
VALUES ('admin.templates', 'Templates', 'admin', 175, NULL)
ON CONFLICT (resource) DO UPDATE SET
    label = EXCLUDED.label,
    parent_resource = EXCLUDED.parent_resource,
    sort_order = EXCLUDED.sort_order,
    is_active = true;

INSERT INTO tenant_permissions (tenant_id, branch_id, resource, action, scope, description)
SELECT b.tenant_id, b.id, 'admin.templates', a.action, 'branch', a.description
FROM tenant_branches b
CROSS JOIN (VALUES
    ('access', 'Open template management'),
    ('read', 'View branch templates'),
    ('write', 'Create and edit branch templates'),
    ('delete', 'Archive branch templates')
) AS a(action, description)
ON CONFLICT DO NOTHING;

INSERT INTO tenant_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM tenant_roles r
JOIN tenant_permissions p ON p.branch_id = r.branch_id
WHERE r.name IN ('branch_admin', 'executive')
  AND p.resource = 'admin.templates'
ON CONFLICT (role_id, permission_id) DO NOTHING;
