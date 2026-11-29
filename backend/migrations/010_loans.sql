-- Employee loans with a fixed installment schedule deducted through payroll.

CREATE TABLE IF NOT EXISTS loans (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    principal BIGINT NOT NULL CHECK (principal > 0),
    tenor_months INT NOT NULL CHECK (tenor_months > 0),
    start_month DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paid_off', 'closed')),
    notes TEXT,
    created_by UUID REFERENCES users(id),
    closed_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_loans_employee ON loans(company_id, employee_external_id, status);

CREATE TABLE IF NOT EXISTS loan_installments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    loan_id UUID NOT NULL REFERENCES loans(id) ON DELETE RESTRICT,
    seq INT NOT NULL,
    due_month DATE NOT NULL,
    amount BIGINT NOT NULL CHECK (amount > 0),
    status VARCHAR(20) NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'deducted', 'cancelled')),
    payroll_period_id UUID REFERENCES payroll_periods(id),
    deducted_at TIMESTAMP WITH TIME ZONE,
    UNIQUE (loan_id, seq)
);
CREATE INDEX IF NOT EXISTS idx_loan_installments_due ON loan_installments(due_month, status);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','loans.view'),('Super Admin','loans.manage'),
    ('HR Payroll','loans.view'),('HR Payroll','loans.manage'),
    ('Finance','loans.view'),('Auditor','loans.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
