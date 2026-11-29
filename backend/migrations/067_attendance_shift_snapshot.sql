-- Each attendance row keeps the shift times it was measured against, so editing a shift later never rewrites history.
-- Rows created before this migration have no copy (NULL) and are measured against the shift in force.
ALTER TABLE attendance_records
    ADD COLUMN IF NOT EXISTS shift_id UUID REFERENCES shifts(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS shift_start_min INT,
    ADD COLUMN IF NOT EXISTS shift_end_min INT,
    ADD COLUMN IF NOT EXISTS shift_grace_min INT;

ALTER TABLE attendance_records DROP CONSTRAINT IF EXISTS attendance_shift_snapshot_check;
ALTER TABLE attendance_records ADD CONSTRAINT attendance_shift_snapshot_check CHECK (
    (shift_start_min IS NULL AND shift_end_min IS NULL AND shift_grace_min IS NULL)
    OR (shift_start_min BETWEEN 0 AND 1439 AND shift_end_min BETWEEN 0 AND 1439 AND shift_start_min <> shift_end_min
        AND shift_grace_min BETWEEN 0 AND 120));

CREATE INDEX IF NOT EXISTS idx_attendance_shift ON attendance_records(shift_id) WHERE shift_id IS NOT NULL;
