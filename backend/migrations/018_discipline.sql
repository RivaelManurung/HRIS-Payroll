CREATE TABLE IF NOT EXISTS disciplinary_cases (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    kind VARCHAR(10) NOT NULL CHECK (kind IN ('verbal', 'sp1', 'sp2', 'sp3')),
    document_number VARCHAR(100),
    issued_date DATE NOT NULL,
    valid_until DATE NOT NULL,
    violation TEXT NOT NULL,
    revoked_at TIMESTAMP WITH TIME ZONE,
    revoke_reason TEXT,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CHECK (valid_until >= issued_date)
);
CREATE INDEX IF NOT EXISTS idx_discipline_employee ON disciplinary_cases(company_id, employee_external_id, issued_date);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','ir.view'),('Super Admin','ir.manage'),('HR Payroll','ir.view'),('HR Payroll','ir.manage'),('Auditor','ir.view')) AS p(role, permission)
  ON r.name = p.role
ON CONFLICT DO NOTHING;
