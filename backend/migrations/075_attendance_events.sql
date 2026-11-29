-- Every clock attempt, accepted or rejected, leaves one immutable row. attendance_records stays the daily summary payroll reads.
-- record_id has no foreign key on purpose: the daily summary can be corrected or rebuilt, the evidence trail must not block that.
-- Retention clears personal columns through `go run ./cmd/migrate purge-attendance-evidence`, which lifts the guard inside one transaction.
CREATE TABLE IF NOT EXISTS attendance_events (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    employee_external_id VARCHAR(100) NOT NULL,
    work_date DATE,
    kind VARCHAR(12) NOT NULL CHECK (kind IN ('clock_in', 'clock_out', 'rejected')),
    result_code VARCHAR(40) NOT NULL,
    server_time TIMESTAMP WITH TIME ZONE NOT NULL,
    latitude NUMERIC(9,6),
    longitude NUMERIC(9,6),
    accuracy_m NUMERIC(8,1),
    location_id UUID REFERENCES work_locations(id) ON DELETE RESTRICT,
    distance_m INT,
    geofence_status VARCHAR(16) NOT NULL CHECK (geofence_status IN ('inside', 'outside', 'no_location', 'low_accuracy', 'disabled')),
    device_hash VARCHAR(64),
    device_status VARCHAR(10) NOT NULL CHECK (device_status IN ('bound', 'new', 'revoked', 'off', 'missing')),
    ip VARCHAR(64),
    user_agent TEXT,
    selfie_ref UUID,
    flags TEXT[] NOT NULL DEFAULT '{}',
    record_id UUID,
    purged_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_attendance_events_employee ON attendance_events(company_id, employee_external_id, server_time DESC);
CREATE INDEX IF NOT EXISTS idx_attendance_events_retention ON attendance_events(company_id, server_time) WHERE purged_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_attendance_events_record ON attendance_events(record_id) WHERE record_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_attendance_events_location ON attendance_events(location_id) WHERE location_id IS NOT NULL;

CREATE OR REPLACE FUNCTION attendance_events_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'attendance_events bersifat append-only; tidak dapat diubah atau dihapus';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS attendance_events_guard ON attendance_events;
CREATE TRIGGER attendance_events_guard BEFORE UPDATE OR DELETE ON attendance_events
  FOR EACH ROW EXECUTE FUNCTION attendance_events_append_only();
DROP TRIGGER IF EXISTS attendance_events_no_truncate ON attendance_events;
CREATE TRIGGER attendance_events_no_truncate BEFORE TRUNCATE ON attendance_events
  FOR EACH STATEMENT EXECUTE FUNCTION attendance_events_append_only();

ALTER TABLE attendance_records
    ADD COLUMN IF NOT EXISTS review_status VARCHAR(12) NOT NULL DEFAULT 'ok',
    ADD COLUMN IF NOT EXISTS flags TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS reviewed_by UUID REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN IF NOT EXISTS review_reason TEXT;
ALTER TABLE attendance_records DROP CONSTRAINT IF EXISTS attendance_review_status_check;
ALTER TABLE attendance_records ADD CONSTRAINT attendance_review_status_check CHECK (review_status IN ('ok', 'needs_review', 'reviewed'));
CREATE INDEX IF NOT EXISTS idx_attendance_needs_review ON attendance_records(company_id, work_date) WHERE review_status = 'needs_review';
