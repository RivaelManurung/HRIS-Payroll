-- DB-04 / DB-05 / DB-11 / DB-13 / FIN-23: payroll history is not deletable, locked periods are frozen in the database,
-- and one run, one item per employee and one payslip per item are enforced by constraints.

-- DB-05: migration 040 only emitted a NOTICE on duplicates, so the index may be missing. Fail loudly here instead.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM employee_snapshots WHERE period_id IS NOT NULL
             GROUP BY company_id, employee_external_id, period_id HAVING COUNT(*) > 1) THEN
    RAISE EXCEPTION 'employee_snapshots memiliki snapshot ganda per periode; bersihkan sebelum migrasi ini';
  END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS uq_snapshot_per_period
  ON employee_snapshots (company_id, employee_external_id, period_id) WHERE period_id IS NOT NULL;

-- Cascades from a period or company must never erase payroll history. items and payslips keep CASCADE from their run
-- because recalculation replaces a run; the guard below blocks that for locked and paid periods.
ALTER TABLE payroll_runs DROP CONSTRAINT IF EXISTS payroll_runs_period_id_fkey;
ALTER TABLE payroll_runs ADD CONSTRAINT payroll_runs_period_id_fkey
  FOREIGN KEY (period_id) REFERENCES payroll_periods(id) ON DELETE RESTRICT;
ALTER TABLE payroll_periods DROP CONSTRAINT IF EXISTS payroll_periods_company_id_fkey;
ALTER TABLE payroll_periods ADD CONSTRAINT payroll_periods_company_id_fkey
  FOREIGN KEY (company_id) REFERENCES companies(id) ON DELETE RESTRICT;

-- DB-11 uniqueness (the unique indexes also cover the FK columns for DB-14).
CREATE UNIQUE INDEX IF NOT EXISTS uq_payroll_runs_period ON payroll_runs (period_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_payslips_item ON payslips (payroll_item_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_payroll_items_run_snapshot ON payroll_items (run_id, employee_snapshot_id);

-- DB-11 arithmetic. pph21_amount may be negative (December refund) and net_income also depends on non-taxable
-- allowances that have no column, so neither is constrained here.
ALTER TABLE payroll_items DROP CONSTRAINT IF EXISTS ck_items_nonneg;
ALTER TABLE payroll_items ADD CONSTRAINT ck_items_nonneg CHECK (
  base_salary >= 0 AND fixed_allowances >= 0 AND variable_allowances >= 0 AND overtime_amount >= 0
  AND bonus_amount >= 0 AND kpi_bonus_amount >= 0 AND bpjs_employee >= 0 AND bpjs_employer >= 0
  AND loan_deduction >= 0 AND unpaid_leave_deduction >= 0 AND other_deductions >= 0 AND non_taxable_reimbursement >= 0);
ALTER TABLE payroll_items DROP CONSTRAINT IF EXISTS ck_items_gross;
ALTER TABLE payroll_items ADD CONSTRAINT ck_items_gross CHECK (
  gross_income = base_salary + fixed_allowances + variable_allowances + overtime_amount + bonus_amount + kpi_bonus_amount);

-- FIN-23 / DB-13: a locked or paid period is immutable. The only allowed change is a payslip being viewed, or
-- published once (NULL -> value), which the lock transition itself performs after setting the status.
CREATE OR REPLACE FUNCTION payroll_history_guard() RETURNS trigger AS $$
DECLARE
  pid uuid;
  st  text;
BEGIN
  IF TG_TABLE_NAME = 'payroll_runs' THEN
    pid := OLD.period_id;
  ELSIF TG_TABLE_NAME = 'payroll_items' THEN
    SELECT r.period_id INTO pid FROM payroll_runs r WHERE r.id = OLD.run_id;
  ELSE
    SELECT r.period_id INTO pid FROM payroll_items i JOIN payroll_runs r ON r.id = i.run_id WHERE i.id = OLD.payroll_item_id;
  END IF;
  SELECT status INTO st FROM payroll_periods WHERE id = pid;
  IF st IN ('locked', 'paid') THEN
    IF TG_TABLE_NAME = 'payslips' AND TG_OP = 'UPDATE'
       AND NEW.payroll_item_id = OLD.payroll_item_id
       AND NEW.file_path IS NOT DISTINCT FROM OLD.file_path
       AND NEW.created_at IS NOT DISTINCT FROM OLD.created_at
       AND (OLD.published_at IS NULL OR NEW.published_at IS NOT DISTINCT FROM OLD.published_at) THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'periode payroll berstatus % tidak dapat diubah', st;
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION payroll_history_no_truncate() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'riwayat payroll tidak dapat dikosongkan';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_payroll_runs_guard ON payroll_runs;
CREATE TRIGGER trg_payroll_runs_guard BEFORE UPDATE OR DELETE ON payroll_runs
  FOR EACH ROW EXECUTE FUNCTION payroll_history_guard();
DROP TRIGGER IF EXISTS trg_payroll_items_guard ON payroll_items;
CREATE TRIGGER trg_payroll_items_guard BEFORE UPDATE OR DELETE ON payroll_items
  FOR EACH ROW EXECUTE FUNCTION payroll_history_guard();
DROP TRIGGER IF EXISTS trg_payslips_guard ON payslips;
CREATE TRIGGER trg_payslips_guard BEFORE UPDATE OR DELETE ON payslips
  FOR EACH ROW EXECUTE FUNCTION payroll_history_guard();

DROP TRIGGER IF EXISTS trg_payroll_runs_no_truncate ON payroll_runs;
CREATE TRIGGER trg_payroll_runs_no_truncate BEFORE TRUNCATE ON payroll_runs
  FOR EACH STATEMENT EXECUTE FUNCTION payroll_history_no_truncate();
DROP TRIGGER IF EXISTS trg_payroll_items_no_truncate ON payroll_items;
CREATE TRIGGER trg_payroll_items_no_truncate BEFORE TRUNCATE ON payroll_items
  FOR EACH STATEMENT EXECUTE FUNCTION payroll_history_no_truncate();
DROP TRIGGER IF EXISTS trg_payslips_no_truncate ON payslips;
CREATE TRIGGER trg_payslips_no_truncate BEFORE TRUNCATE ON payslips
  FOR EACH STATEMENT EXECUTE FUNCTION payroll_history_no_truncate();
