INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','payroll.simulate'),('HR Payroll','payroll.simulate'),('Finance','payroll.simulate'),('Auditor','payroll.simulate')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
