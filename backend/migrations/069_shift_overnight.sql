-- A shift whose end_min is not after start_min ends the next day (22:00-06:00 is stored as 1320 and 360).
-- Equal times are refused: a zero-length shift is a typo and a 24 hour shift is not supported.
-- grace_min becomes optional; NULL falls back to the company setting attendance.late_grace_min.
ALTER TABLE shifts DROP CONSTRAINT IF EXISTS shifts_check;
ALTER TABLE shifts DROP CONSTRAINT IF EXISTS shifts_end_min_check;
ALTER TABLE shifts DROP CONSTRAINT IF EXISTS shifts_end_min_range;
ALTER TABLE shifts DROP CONSTRAINT IF EXISTS shifts_duration_nonzero;
ALTER TABLE shifts ADD CONSTRAINT shifts_end_min_range CHECK (end_min BETWEEN 0 AND 1439);
ALTER TABLE shifts ADD CONSTRAINT shifts_duration_nonzero CHECK (end_min <> start_min);
ALTER TABLE shifts ALTER COLUMN grace_min DROP NOT NULL;
ALTER TABLE shifts ALTER COLUMN grace_min DROP DEFAULT;
