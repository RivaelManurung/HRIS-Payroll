-- Money already cut from an employee that no loan could absorb at period lock (policy loan.unapplied_deduction_policy =
-- carry_forward). The next calculation consumes it. Rows are never deleted and only the open -> applied/void transition
-- is allowed, so the credit trail stays complete.
CREATE TABLE IF NOT EXISTS employee_payroll_credits (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_external_id VARCHAR(50) NOT NULL,
    amount BIGINT NOT NULL CHECK (amount > 0),
    source_period_id UUID NOT NULL REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    status VARCHAR(10) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'applied', 'void')),
    applied_period_id UUID REFERENCES payroll_periods(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((status = 'applied') = (applied_period_id IS NOT NULL)),
    UNIQUE (source_period_id, employee_external_id)
);
CREATE INDEX IF NOT EXISTS idx_payroll_credits_open ON employee_payroll_credits(company_id, employee_external_id, status);
CREATE INDEX IF NOT EXISTS idx_payroll_credits_applied_period ON employee_payroll_credits(applied_period_id);

CREATE OR REPLACE FUNCTION employee_payroll_credits_guard() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'UPDATE' THEN
    IF OLD.status = 'open' AND NEW.status IN ('applied', 'void')
       AND NEW.id = OLD.id AND NEW.company_id = OLD.company_id AND NEW.employee_external_id = OLD.employee_external_id
       AND NEW.amount = OLD.amount AND NEW.source_period_id = OLD.source_period_id AND NEW.created_at = OLD.created_at THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'kredit payroll hanya dapat berpindah dari open ke applied atau void';
  END IF;
  RAISE EXCEPTION 'kredit payroll tidak dapat dihapus';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS employee_payroll_credits_row_guard ON employee_payroll_credits;
CREATE TRIGGER employee_payroll_credits_row_guard BEFORE UPDATE OR DELETE ON employee_payroll_credits
  FOR EACH ROW EXECUTE FUNCTION employee_payroll_credits_guard();
DROP TRIGGER IF EXISTS employee_payroll_credits_no_truncate ON employee_payroll_credits;
CREATE TRIGGER employee_payroll_credits_no_truncate BEFORE TRUNCATE ON employee_payroll_credits
  FOR EACH STATEMENT EXECUTE FUNCTION employee_payroll_credits_guard();
