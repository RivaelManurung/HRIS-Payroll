-- A locked or paid payroll period freezes the attendance it was paid on. The application answers PERIOD_LOCKED first;
-- this trigger is the backstop for any other writer. Review columns (review_status, flags, reviewed_*) stay editable
-- because anomaly review does not change what payroll reads.
CREATE OR REPLACE FUNCTION attendance_locked_period(p_company UUID, p_date DATE) RETURNS TEXT AS $$
  SELECT name FROM payroll_periods
  WHERE company_id = p_company AND status IN ('locked', 'paid') AND p_date BETWEEN start_date AND end_date
  ORDER BY start_date LIMIT 1
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE FUNCTION attendance_period_guard() RETURNS trigger AS $$
DECLARE locked TEXT;
BEGIN
  IF TG_OP = 'UPDATE' AND NOT (
       NEW.company_id IS DISTINCT FROM OLD.company_id OR NEW.employee_external_id IS DISTINCT FROM OLD.employee_external_id
    OR NEW.work_date IS DISTINCT FROM OLD.work_date OR NEW.clock_in IS DISTINCT FROM OLD.clock_in OR NEW.clock_out IS DISTINCT FROM OLD.clock_out
    OR NEW.late_minutes IS DISTINCT FROM OLD.late_minutes OR NEW.early_leave_minutes IS DISTINCT FROM OLD.early_leave_minutes
    OR NEW.source IS DISTINCT FROM OLD.source OR NEW.shift_id IS DISTINCT FROM OLD.shift_id
    OR NEW.shift_start_min IS DISTINCT FROM OLD.shift_start_min OR NEW.shift_end_min IS DISTINCT FROM OLD.shift_end_min
    OR NEW.shift_grace_min IS DISTINCT FROM OLD.shift_grace_min) THEN
    RETURN NEW;
  END IF;
  IF TG_OP <> 'INSERT' THEN
    locked := attendance_locked_period(OLD.company_id, OLD.work_date);
  END IF;
  IF locked IS NULL AND TG_OP <> 'DELETE' THEN
    locked := attendance_locked_period(NEW.company_id, NEW.work_date);
  END IF;
  IF locked IS NOT NULL THEN
    RAISE EXCEPTION 'PERIOD_LOCKED: absensi pada periode payroll % sudah dikunci', locked;
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_attendance_period_guard ON attendance_records;
CREATE TRIGGER trg_attendance_period_guard BEFORE INSERT OR UPDATE OR DELETE ON attendance_records
  FOR EACH ROW EXECUTE FUNCTION attendance_period_guard();

CREATE INDEX IF NOT EXISTS idx_payroll_periods_company_dates ON payroll_periods (company_id, start_date, end_date);
