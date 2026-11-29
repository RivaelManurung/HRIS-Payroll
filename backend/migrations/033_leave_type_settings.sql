ALTER TABLE leave_types ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE leave_types ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_leave_type_code ON leave_types(company_id, code);
ALTER TABLE leave_types DROP CONSTRAINT IF EXISTS leave_types_max_days_check;
ALTER TABLE leave_types ADD CONSTRAINT leave_types_max_days_check CHECK (max_consecutive_days IS NULL OR max_consecutive_days BETWEEN 1 AND 365);
