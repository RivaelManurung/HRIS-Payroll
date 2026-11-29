-- THR and bonus runs: computed per employee, reviewed, then applied to a payroll period as variable inputs.

CREATE TABLE IF NOT EXISTS bonus_runs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    kind VARCHAR(10) NOT NULL CHECK (kind IN ('thr', 'bonus')),
    name VARCHAR(150) NOT NULL,
    period_id UUID NOT NULL REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    reference_date DATE NOT NULL,
    multiplier NUMERIC(8, 4) NOT NULL DEFAULT 1,
    fixed_amount BIGINT CHECK (fixed_amount IS NULL OR fixed_amount > 0),
    status VARCHAR(10) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'applied', 'cancelled')),
    created_by UUID REFERENCES users(id),
    applied_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
-- One live THR run per period, so THR cannot be paid twice by accident.
CREATE UNIQUE INDEX IF NOT EXISTS uq_bonus_runs_thr ON bonus_runs(company_id, period_id)
    WHERE kind = 'thr' AND status IN ('draft', 'applied');

CREATE TABLE IF NOT EXISTS bonus_items (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    run_id UUID NOT NULL REFERENCES bonus_runs(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    service_months INT NOT NULL DEFAULT 0,
    basis_amount BIGINT NOT NULL DEFAULT 0,
    amount BIGINT NOT NULL CHECK (amount >= 0),
    excluded BOOLEAN NOT NULL DEFAULT FALSE,
    notes TEXT,
    UNIQUE (run_id, employee_external_id)
);

INSERT INTO pay_components (id, company_id, code, name, type, is_taxable, is_bpjs_base, is_fixed, default_amount)
SELECT uuid_generate_v4(), c.id, 'BONUS', 'Bonus', 'bonus', TRUE, FALSE, FALSE, 0 FROM companies c
ON CONFLICT (company_id, code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','bonus.view'),('Super Admin','bonus.manage'),
    ('HR Payroll','bonus.view'),('HR Payroll','bonus.manage'),
    ('Finance','bonus.view'),('Auditor','bonus.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
