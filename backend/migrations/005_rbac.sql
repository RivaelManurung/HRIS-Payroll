-- Permission-based RBAC. Roles stay in `roles`; what a role may do lives in `role_permissions`.
-- Seed mirrors the behaviour that existed when roles were checked by name (see rbac.DefaultRolePermissions).

ALTER TABLE roles ADD COLUMN IF NOT EXISTS is_system BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE roles SET is_system = TRUE WHERE name = 'Super Admin';

CREATE TABLE IF NOT EXISTS role_permissions (
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission VARCHAR(100) NOT NULL,
    PRIMARY KEY (role_id, permission)
);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','admin.access'),('Super Admin','employees.view'),('Super Admin','employees.sensitive'),('Super Admin','employees.sync'),
    ('Super Admin','payroll.view'),('Super Admin','payroll.manage'),('Super Admin','payroll.review'),('Super Admin','payroll.approve'),
    ('Super Admin','payroll.lock'),('Super Admin','payroll.export'),('Super Admin','approvals.decide_all'),('Super Admin','approvals.decide_team'),
    ('Super Admin','approvals.decide_money'),('Super Admin','leave.manage'),('Super Admin','kpi.view'),('Super Admin','settings.view'),
    ('Super Admin','roles.manage'),('Super Admin','users.manage'),

    ('HR Payroll','admin.access'),('HR Payroll','employees.view'),('HR Payroll','employees.sensitive'),('HR Payroll','employees.sync'),
    ('HR Payroll','payroll.view'),('HR Payroll','payroll.manage'),('HR Payroll','payroll.review'),('HR Payroll','payroll.lock'),
    ('HR Payroll','payroll.export'),('HR Payroll','approvals.decide_all'),('HR Payroll','leave.manage'),('HR Payroll','kpi.view'),
    ('HR Payroll','settings.view'),

    ('Finance','admin.access'),('Finance','employees.view'),('Finance','payroll.view'),('Finance','payroll.approve'),
    ('Finance','payroll.export'),('Finance','approvals.decide_money'),('Finance','settings.view'),

    ('Approver','admin.access'),('Approver','employees.view'),('Approver','payroll.view'),('Approver','payroll.approve'),
    ('Approver','approvals.decide_money'),('Approver','settings.view'),

    ('Auditor','admin.access'),('Auditor','employees.view'),('Auditor','payroll.view'),('Auditor','kpi.view'),('Auditor','settings.view'),

    ('Supervisor','approvals.decide_team')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
