-- Per-employee pay component assignments with effective dates. History is kept: changes close the old row.

CREATE TABLE IF NOT EXISTS employee_compensations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    pay_component_id UUID NOT NULL REFERENCES pay_components(id) ON DELETE RESTRICT,
    amount BIGINT NOT NULL CHECK (amount > 0),
    effective_start DATE NOT NULL,
    effective_end DATE,
    notes TEXT,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CHECK (effective_end IS NULL OR effective_end >= effective_start)
);
CREATE INDEX IF NOT EXISTS idx_comp_employee ON employee_compensations(company_id, employee_external_id, effective_start);
CREATE INDEX IF NOT EXISTS idx_comp_component ON employee_compensations(pay_component_id);
-- At most one open-ended assignment per employee and component.
CREATE UNIQUE INDEX IF NOT EXISTS uq_comp_open ON employee_compensations(company_id, employee_external_id, pay_component_id)
    WHERE effective_end IS NULL;

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','compensation.view'),('Super Admin','compensation.manage'),
    ('HR Payroll','compensation.view'),('HR Payroll','compensation.manage'),
    ('Finance','compensation.view'),('Auditor','compensation.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
