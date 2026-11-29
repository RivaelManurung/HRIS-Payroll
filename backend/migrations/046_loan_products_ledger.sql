CREATE TABLE IF NOT EXISTS loan_products (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    max_salary_multiple NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (max_salary_multiple >= 0),
    max_amount BIGINT NOT NULL DEFAULT 0 CHECK (max_amount >= 0),
    max_tenor_months INT NOT NULL DEFAULT 24 CHECK (max_tenor_months BETWEEN 1 AND 120),
    min_service_months INT NOT NULL DEFAULT 0 CHECK (min_service_months >= 0),
    method VARCHAR(12) NOT NULL DEFAULT 'NONE' CHECK (method IN ('NONE', 'FLAT', 'ANNUITY')),
    rate_bps INT NOT NULL DEFAULT 0 CHECK (rate_bps BETWEEN 0 AND 10000),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name),
    CHECK (method <> 'NONE' OR rate_bps = 0)
);

INSERT INTO loan_products (company_id, name, max_salary_multiple, max_tenor_months)
SELECT c.id, 'Pinjaman karyawan',
       COALESCE((SELECT (s.value #>> '{}')::numeric FROM company_settings s WHERE s.company_id = c.id AND s.key = 'loan.max_salary_multiple'), 3),
       COALESCE((SELECT (s.value #>> '{}')::int FROM company_settings s WHERE s.company_id = c.id AND s.key = 'loan.max_tenor_months'), 24)
FROM companies c
ON CONFLICT DO NOTHING;

ALTER TABLE loans ADD COLUMN IF NOT EXISTS product_id UUID REFERENCES loan_products(id) ON DELETE RESTRICT;
ALTER TABLE loans ADD COLUMN IF NOT EXISTS method VARCHAR(12) NOT NULL DEFAULT 'NONE';
ALTER TABLE loans ADD COLUMN IF NOT EXISTS rate_bps INT NOT NULL DEFAULT 0;
ALTER TABLE loans ADD COLUMN IF NOT EXISTS rules_snapshot JSONB NOT NULL DEFAULT '{}';
UPDATE loans l SET product_id = p.id
FROM loan_products p WHERE p.company_id = l.company_id AND p.name = 'Pinjaman karyawan' AND l.product_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_loans_product ON loans(product_id);

ALTER TABLE loan_installments ADD COLUMN IF NOT EXISTS principal_amount BIGINT;
ALTER TABLE loan_installments ADD COLUMN IF NOT EXISTS interest_amount BIGINT;
UPDATE loan_installments SET principal_amount = amount, interest_amount = 0 WHERE principal_amount IS NULL;
ALTER TABLE loan_installments ALTER COLUMN principal_amount SET NOT NULL;
ALTER TABLE loan_installments ALTER COLUMN interest_amount SET NOT NULL;
ALTER TABLE loan_installments DROP CONSTRAINT IF EXISTS loan_installments_split_check;
ALTER TABLE loan_installments ADD CONSTRAINT loan_installments_split_check
    CHECK (principal_amount >= 0 AND interest_amount >= 0 AND amount = principal_amount + interest_amount);

CREATE TABLE IF NOT EXISTS loan_ledger (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    loan_id UUID NOT NULL REFERENCES loans(id) ON DELETE RESTRICT,
    kind VARCHAR(12) NOT NULL CHECK (kind IN ('disbursement', 'payment', 'reversal')),
    component VARCHAR(10) NOT NULL CHECK (component IN ('principal', 'interest')),
    amount BIGINT NOT NULL CHECK (amount > 0),
    value_date DATE NOT NULL,
    payroll_period_id UUID REFERENCES payroll_periods(id),
    reverses_id UUID REFERENCES loan_ledger(id),
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_loan_ledger_loan ON loan_ledger(loan_id, value_date);
CREATE INDEX IF NOT EXISTS idx_loan_ledger_period ON loan_ledger(payroll_period_id);
-- One payroll payment per component per period, so a re-run of the lock cannot double-deduct.
CREATE UNIQUE INDEX IF NOT EXISTS uq_loan_ledger_payroll_payment
    ON loan_ledger(loan_id, payroll_period_id, kind, component)
    WHERE payroll_period_id IS NOT NULL AND kind = 'payment';

CREATE OR REPLACE FUNCTION loan_ledger_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'riwayat pinjaman tidak dapat diubah atau dihapus; buat baris koreksi';
END $$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS loan_ledger_guard ON loan_ledger;
CREATE TRIGGER loan_ledger_guard BEFORE UPDATE OR DELETE ON loan_ledger FOR EACH ROW EXECUTE FUNCTION loan_ledger_append_only();
DROP TRIGGER IF EXISTS loan_ledger_no_truncate ON loan_ledger;
CREATE TRIGGER loan_ledger_no_truncate BEFORE TRUNCATE ON loan_ledger FOR EACH STATEMENT EXECUTE FUNCTION loan_ledger_append_only();

-- Idempotent: legacy loans get an opening row and their deducted installments become payments.
CREATE OR REPLACE FUNCTION loan_backfill_ledger() RETURNS void AS $$
BEGIN
  INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date)
  SELECT l.id, 'disbursement', 'principal', l.principal, l.start_month
  FROM loans l
  WHERE NOT EXISTS (SELECT 1 FROM loan_ledger x WHERE x.loan_id = l.id AND x.kind = 'disbursement');

  INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, payroll_period_id)
  SELECT i.loan_id, 'payment', c.component, c.amount, MAX(i.deducted_at)::date, i.payroll_period_id
  FROM loan_installments i
  CROSS JOIN LATERAL (VALUES ('principal', i.principal_amount), ('interest', i.interest_amount)) AS c(component, amount)
  WHERE i.status = 'deducted' AND i.payroll_period_id IS NOT NULL AND c.amount > 0
  GROUP BY i.loan_id, i.payroll_period_id, c.component, c.amount
  ON CONFLICT DO NOTHING;
END $$ LANGUAGE plpgsql;
SELECT loan_backfill_ledger();
