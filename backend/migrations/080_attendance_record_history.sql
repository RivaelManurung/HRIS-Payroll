-- Before/after trail of every change to a daily attendance record. record_id has no foreign key on purpose, like
-- attendance_events: the summary row may be rebuilt, the trail must not block that or vanish with it.
CREATE TABLE IF NOT EXISTS attendance_record_history (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    record_id UUID NOT NULL,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_external_id VARCHAR(100) NOT NULL,
    work_date DATE NOT NULL,
    before JSONB,
    after JSONB NOT NULL,
    change_kind VARCHAR(16) NOT NULL CHECK (change_kind IN ('correction', 'hr_correction', 'clock')),
    request_id UUID REFERENCES attendance_correction_requests(id) ON DELETE RESTRICT,
    changed_by UUID REFERENCES users(id),
    changed_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_attendance_history_record ON attendance_record_history (record_id, changed_at);
CREATE INDEX IF NOT EXISTS idx_attendance_history_employee ON attendance_record_history (company_id, employee_external_id, work_date);
CREATE INDEX IF NOT EXISTS idx_attendance_history_request ON attendance_record_history (request_id) WHERE request_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_attendance_history_changed_by ON attendance_record_history (changed_by) WHERE changed_by IS NOT NULL;

CREATE OR REPLACE FUNCTION attendance_record_history_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'attendance_record_history bersifat append-only; tidak dapat diubah atau dihapus';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS attendance_record_history_guard ON attendance_record_history;
CREATE TRIGGER attendance_record_history_guard BEFORE UPDATE OR DELETE ON attendance_record_history
  FOR EACH ROW EXECUTE FUNCTION attendance_record_history_append_only();
DROP TRIGGER IF EXISTS attendance_record_history_no_truncate ON attendance_record_history;
CREATE TRIGGER attendance_record_history_no_truncate BEFORE TRUNCATE ON attendance_record_history
  FOR EACH STATEMENT EXECUTE FUNCTION attendance_record_history_append_only();

-- A correction leaves an evidence-trail row too.
ALTER TABLE attendance_events DROP CONSTRAINT IF EXISTS attendance_events_kind_check;
ALTER TABLE attendance_events ADD CONSTRAINT attendance_events_kind_check CHECK (kind IN ('clock_in', 'clock_out', 'rejected', 'correction'));
