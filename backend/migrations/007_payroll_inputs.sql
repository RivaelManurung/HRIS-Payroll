-- A request feeds payroll at most once, and two new permissions.

CREATE UNIQUE INDEX IF NOT EXISTS uq_variable_inputs_source_ref
    ON variable_inputs(source, source_ref_id) WHERE source_ref_id IS NOT NULL;

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','payroll.inputs'),('Super Admin','payroll.pay'),
    ('HR Payroll','payroll.inputs'),
    ('Finance','payroll.pay')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
