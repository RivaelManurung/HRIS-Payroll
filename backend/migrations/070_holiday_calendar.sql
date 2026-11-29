-- Managed holiday calendar: company_id NULL stays the shared national calendar, a company row belongs to that company.
-- Rows are deactivated, never deleted, because payroll and attendance history refer to them.
ALTER TABLE holidays
    ADD COLUMN IF NOT EXISTS kind VARCHAR(20),
    ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP;

UPDATE holidays SET kind = CASE WHEN is_joint_leave THEN 'joint_leave' WHEN company_id IS NULL THEN 'national' ELSE 'company' END WHERE kind IS NULL;
ALTER TABLE holidays ALTER COLUMN kind SET NOT NULL;
ALTER TABLE holidays ALTER COLUMN kind SET DEFAULT 'company';
ALTER TABLE holidays DROP CONSTRAINT IF EXISTS holidays_kind_check;
ALTER TABLE holidays ADD CONSTRAINT holidays_kind_check CHECK (kind IN ('national', 'joint_leave', 'company'));

CREATE UNIQUE INDEX IF NOT EXISTS uq_holidays_company_date ON holidays(company_id, date) NULLS NOT DISTINCT;
CREATE INDEX IF NOT EXISTS idx_holidays_company_year ON holidays(company_id, year);
