CREATE TABLE IF NOT EXISTS payroll_adjustments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    period_id UUID NOT NULL REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    employee_external_id VARCHAR(100) NOT NULL,
    kind VARCHAR(10) NOT NULL CHECK (kind IN ('earning', 'deduction')),
    label VARCHAR(100) NOT NULL,
    amount BIGINT NOT NULL CHECK (amount BETWEEN 1 AND 999999999999),
    reason TEXT NOT NULL,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    cancelled_at TIMESTAMP WITH TIME ZONE,
    cancelled_by UUID REFERENCES users(id),
    cancel_reason TEXT
);
CREATE INDEX IF NOT EXISTS idx_adjustments_period ON payroll_adjustments(period_id, employee_external_id);
