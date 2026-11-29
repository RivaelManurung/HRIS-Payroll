-- FIN-11: stamp every change to a period's variable inputs or manual adjustments (including deletes), so review,
-- approval and lock can refuse a calculation that is older than its inputs.
ALTER TABLE payroll_periods ADD COLUMN IF NOT EXISTS inputs_changed_at TIMESTAMPTZ;

CREATE OR REPLACE FUNCTION touch_period_inputs() RETURNS trigger AS $$
BEGIN
    UPDATE payroll_periods SET inputs_changed_at = clock_timestamp()
    WHERE id = CASE WHEN TG_OP = 'DELETE' THEN OLD.period_id ELSE NEW.period_id END;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_touch_period_inputs ON variable_inputs;
CREATE TRIGGER trg_touch_period_inputs AFTER INSERT OR UPDATE OR DELETE ON variable_inputs
    FOR EACH ROW EXECUTE FUNCTION touch_period_inputs();

DROP TRIGGER IF EXISTS trg_touch_period_adjustments ON payroll_adjustments;
CREATE TRIGGER trg_touch_period_adjustments AFTER INSERT OR UPDATE OR DELETE ON payroll_adjustments
    FOR EACH ROW EXECUTE FUNCTION touch_period_inputs();

-- FIN-20: a period must name a real month; finer date rules live in the handler.
ALTER TABLE payroll_periods DROP CONSTRAINT IF EXISTS payroll_periods_month_check;
ALTER TABLE payroll_periods ADD CONSTRAINT payroll_periods_month_check CHECK (month BETWEEN 1 AND 12);
ALTER TABLE payroll_periods DROP CONSTRAINT IF EXISTS payroll_periods_year_check;
ALTER TABLE payroll_periods ADD CONSTRAINT payroll_periods_year_check CHECK (year BETWEEN 2000 AND 2100);
ALTER TABLE payroll_periods DROP CONSTRAINT IF EXISTS payroll_periods_dates_check;
ALTER TABLE payroll_periods ADD CONSTRAINT payroll_periods_dates_check CHECK (start_date <= end_date);

-- DB-10: salary rows must be positive, bounded, ordered, and one per effective date (the latest-row lookup needs it).
ALTER TABLE salary_structures DROP CONSTRAINT IF EXISTS salary_structures_base_salary_check;
ALTER TABLE salary_structures ADD CONSTRAINT salary_structures_base_salary_check CHECK (base_salary > 0 AND base_salary <= 999999999999);
ALTER TABLE salary_structures DROP CONSTRAINT IF EXISTS salary_structures_dates_check;
ALTER TABLE salary_structures ADD CONSTRAINT salary_structures_dates_check CHECK (effective_end_date IS NULL OR effective_end_date >= effective_start_date);
CREATE UNIQUE INDEX IF NOT EXISTS uq_salary_structures_effective ON salary_structures (company_id, employee_external_id, effective_start_date);
