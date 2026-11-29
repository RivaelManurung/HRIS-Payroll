-- Employee-filed attendance corrections that a supervisor or attendance.manage holder decides. No hard delete: status moves only
-- pending -> approved | rejected | cancelled, and the trigger refuses any other change.
CREATE TABLE IF NOT EXISTS attendance_correction_requests (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_external_id VARCHAR(100) NOT NULL,
    work_date DATE NOT NULL,
    requested_clock_in TIMESTAMP WITH TIME ZONE NOT NULL,
    requested_clock_out TIMESTAMP WITH TIME ZONE,
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) >= 10),
    status VARCHAR(12) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    requested_by UUID NOT NULL REFERENCES users(id),
    decided_by UUID REFERENCES users(id),
    decided_at TIMESTAMP WITH TIME ZONE,
    decision_note TEXT,
    original JSONB NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (requested_clock_out IS NULL OR requested_clock_out >= requested_clock_in),
    CHECK (status IN ('pending', 'cancelled') OR (decided_by IS NOT NULL AND decided_at IS NOT NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_attendance_correction_pending
    ON attendance_correction_requests (company_id, employee_external_id, work_date) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_attendance_correction_employee ON attendance_correction_requests (company_id, employee_external_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_attendance_correction_status ON attendance_correction_requests (company_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_attendance_correction_requested_by ON attendance_correction_requests (requested_by);
CREATE INDEX IF NOT EXISTS idx_attendance_correction_decided_by ON attendance_correction_requests (decided_by) WHERE decided_by IS NOT NULL;

CREATE OR REPLACE FUNCTION attendance_correction_guard() RETURNS trigger AS $$
BEGIN
  IF TG_OP IN ('DELETE', 'TRUNCATE') THEN
    RAISE EXCEPTION 'pengajuan koreksi absensi tidak dapat dihapus';
  END IF;
  IF OLD.status <> 'pending' THEN
    RAISE EXCEPTION 'pengajuan koreksi absensi yang sudah diputuskan tidak dapat diubah';
  END IF;
  IF NEW.company_id <> OLD.company_id OR NEW.employee_external_id <> OLD.employee_external_id OR NEW.work_date <> OLD.work_date
     OR NEW.requested_clock_in <> OLD.requested_clock_in OR NEW.requested_clock_out IS DISTINCT FROM OLD.requested_clock_out
     OR NEW.reason <> OLD.reason OR NEW.requested_by <> OLD.requested_by OR NEW.original <> OLD.original THEN
    RAISE EXCEPTION 'isi pengajuan koreksi absensi tidak dapat diubah';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS attendance_correction_requests_guard ON attendance_correction_requests;
CREATE TRIGGER attendance_correction_requests_guard BEFORE UPDATE OR DELETE ON attendance_correction_requests
  FOR EACH ROW EXECUTE FUNCTION attendance_correction_guard();
DROP TRIGGER IF EXISTS attendance_correction_requests_no_truncate ON attendance_correction_requests;
CREATE TRIGGER attendance_correction_requests_no_truncate BEFORE TRUNCATE ON attendance_correction_requests
  FOR EACH STATEMENT EXECUTE FUNCTION attendance_correction_guard();
