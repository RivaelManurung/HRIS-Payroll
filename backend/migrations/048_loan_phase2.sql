ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS penalty_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS penalty_kind VARCHAR(16) NOT NULL DEFAULT 'RATE_PER_DAY';
ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS penalty_value BIGINT NOT NULL DEFAULT 0;
ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS penalty_grace_days INT NOT NULL DEFAULT 0;
ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS penalty_cap_pct INT NOT NULL DEFAULT 0;
ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS max_postpone_months INT NOT NULL DEFAULT 3;
ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS payoff_discount_max_pct INT NOT NULL DEFAULT 0;
ALTER TABLE loan_products DROP CONSTRAINT IF EXISTS loan_products_penalty_check;
ALTER TABLE loan_products ADD CONSTRAINT loan_products_penalty_check CHECK (
    penalty_kind IN ('RATE_PER_DAY', 'FLAT_PER_MONTH') AND penalty_value >= 0 AND penalty_grace_days >= 0
    AND penalty_cap_pct BETWEEN 0 AND 100 AND max_postpone_months >= 0 AND payoff_discount_max_pct BETWEEN 0 AND 100);

ALTER TABLE loans DROP CONSTRAINT IF EXISTS loans_status_check;
ALTER TABLE loans ADD CONSTRAINT loans_status_check
    CHECK (status IN ('requested', 'active', 'paid_off', 'closed', 'rejected', 'cancelled'));
ALTER TABLE loans ADD COLUMN IF NOT EXISTS postponed_months INT NOT NULL DEFAULT 0;
ALTER TABLE loans ADD COLUMN IF NOT EXISTS decided_by UUID REFERENCES users(id);
ALTER TABLE loans ADD COLUMN IF NOT EXISTS decision_note TEXT;

ALTER TABLE loan_ledger DROP CONSTRAINT IF EXISTS loan_ledger_kind_check;
ALTER TABLE loan_ledger ADD CONSTRAINT loan_ledger_kind_check CHECK (kind IN ('disbursement', 'payment', 'reversal', 'waiver', 'writeoff'));
ALTER TABLE loan_ledger DROP CONSTRAINT IF EXISTS loan_ledger_component_check;
ALTER TABLE loan_ledger ADD CONSTRAINT loan_ledger_component_check CHECK (component IN ('principal', 'interest', 'penalty'));
ALTER TABLE loan_ledger ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(100);
ALTER TABLE loan_ledger ADD COLUMN IF NOT EXISTS channel VARCHAR(20);
ALTER TABLE loan_ledger ADD COLUMN IF NOT EXISTS note TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS uq_loan_ledger_idempotency ON loan_ledger(loan_id, idempotency_key, component) WHERE idempotency_key IS NOT NULL;

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','loans.approve'),('HR Payroll','loans.approve'),('Finance','loans.approve'),
             ('Super Admin','loans.waive'),('Finance','loans.waive')) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
