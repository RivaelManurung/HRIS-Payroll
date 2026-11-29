INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','reports.view'),('Super Admin','reports.export'),('HR Payroll','reports.view'),('HR Payroll','reports.export'),
             ('Finance','reports.view'),('Finance','reports.export'),('Auditor','reports.view')) AS p(role, permission)
  ON r.name = p.role
ON CONFLICT DO NOTHING;
