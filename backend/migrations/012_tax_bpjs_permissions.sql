-- Reports read finished payroll results; they only need permissions.
INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','tax.view'),('Super Admin','tax.export'),('Super Admin','bpjs.view'),('Super Admin','bpjs.export'),
    ('HR Payroll','tax.view'),('HR Payroll','tax.export'),('HR Payroll','bpjs.view'),('HR Payroll','bpjs.export'),
    ('Finance','tax.view'),('Finance','tax.export'),('Finance','bpjs.view'),('Finance','bpjs.export'),
    ('Auditor','tax.view'),('Auditor','bpjs.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
