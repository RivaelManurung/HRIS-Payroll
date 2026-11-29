-- Employment contracts and mutation history.

CREATE TABLE IF NOT EXISTS employment_contracts (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    contract_type VARCHAR(20) NOT NULL CHECK (contract_type IN ('pkwt', 'pkwtt', 'probation', 'intern')),
    contract_number VARCHAR(100),
    start_date DATE NOT NULL,
    end_date DATE,
    end_reason TEXT,
    notes TEXT,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CHECK (end_date IS NULL OR end_date >= start_date)
);
CREATE INDEX IF NOT EXISTS idx_contracts_employee ON employment_contracts(company_id, employee_external_id, start_date);
CREATE INDEX IF NOT EXISTS idx_contracts_end ON employment_contracts(company_id, end_date);

CREATE TABLE IF NOT EXISTS employee_movements (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('promotion', 'transfer', 'demotion', 'change')),
    effective_date DATE NOT NULL,
    changes JSONB NOT NULL,
    notes TEXT,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_movements_employee ON employee_movements(company_id, employee_external_id, effective_date);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','contracts.view'),('Super Admin','contracts.manage'),
    ('HR Payroll','contracts.view'),('HR Payroll','contracts.manage'),
    ('Auditor','contracts.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
