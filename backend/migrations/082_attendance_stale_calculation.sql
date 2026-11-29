-- Attendance feeds the absence deduction, so a new or changed record inside a period must make that period's
-- calculation stale, exactly like variable inputs do (migration 054). Statement-level so a bulk import stamps once.
CREATE OR REPLACE FUNCTION touch_periods_for_attendance_insert() RETURNS trigger AS $$
BEGIN
  UPDATE payroll_periods p SET inputs_changed_at = clock_timestamp()
  WHERE EXISTS (SELECT 1 FROM new_rows n WHERE n.company_id = p.company_id AND n.work_date BETWEEN p.start_date AND p.end_date);
  RETURN NULL;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION touch_periods_for_attendance_delete() RETURNS trigger AS $$
BEGIN
  UPDATE payroll_periods p SET inputs_changed_at = clock_timestamp()
  WHERE EXISTS (SELECT 1 FROM old_rows o WHERE o.company_id = p.company_id AND o.work_date BETWEEN p.start_date AND p.end_date);
  RETURN NULL;
END $$ LANGUAGE plpgsql;

-- Review-only updates (anomaly clearing) do not change what payroll reads and must not stale a calculation.
CREATE OR REPLACE FUNCTION touch_periods_for_attendance_update() RETURNS trigger AS $$
BEGIN
  UPDATE payroll_periods p SET inputs_changed_at = clock_timestamp()
  WHERE EXISTS (
    SELECT 1 FROM new_rows n JOIN old_rows o ON o.id = n.id
    WHERE (n.company_id <> o.company_id OR n.employee_external_id <> o.employee_external_id OR n.work_date <> o.work_date
        OR n.clock_in IS DISTINCT FROM o.clock_in OR n.clock_out IS DISTINCT FROM o.clock_out
        OR n.late_minutes <> o.late_minutes OR n.early_leave_minutes <> o.early_leave_minutes OR n.source <> o.source)
      AND ((n.company_id = p.company_id AND n.work_date BETWEEN p.start_date AND p.end_date)
        OR (o.company_id = p.company_id AND o.work_date BETWEEN p.start_date AND p.end_date)));
  RETURN NULL;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_attendance_stale_insert ON attendance_records;
CREATE TRIGGER trg_attendance_stale_insert AFTER INSERT ON attendance_records
  REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION touch_periods_for_attendance_insert();
DROP TRIGGER IF EXISTS trg_attendance_stale_update ON attendance_records;
CREATE TRIGGER trg_attendance_stale_update AFTER UPDATE ON attendance_records
  REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION touch_periods_for_attendance_update();
DROP TRIGGER IF EXISTS trg_attendance_stale_delete ON attendance_records;
CREATE TRIGGER trg_attendance_stale_delete AFTER DELETE ON attendance_records
  REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION touch_periods_for_attendance_delete();

DROP TRIGGER IF EXISTS trg_attendance_history_stale ON attendance_record_history;
CREATE TRIGGER trg_attendance_history_stale AFTER INSERT ON attendance_record_history
  REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION touch_periods_for_attendance_insert();
