-- Payroll period approval flow and decision columns for requests.
-- Existing statuses only used draft/calculated/locked, so the CHECKs are safe to add.

ALTER TABLE payroll_periods
    ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMP,
    ADD COLUMN IF NOT EXISTS reviewed_by UUID REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMP,
    ADD COLUMN IF NOT EXISTS approved_by UUID REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS return_note TEXT;

ALTER TABLE payroll_periods
    ADD CONSTRAINT payroll_periods_status_check
    CHECK (status IN ('draft', 'calculated', 'reviewed', 'approved', 'locked', 'paid'));

ALTER TABLE leave_requests
    ADD COLUMN IF NOT EXISTS decided_by UUID REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS decided_at TIMESTAMP,
    ADD COLUMN IF NOT EXISTS decision_note TEXT;

ALTER TABLE leave_requests
    ADD CONSTRAINT leave_requests_status_check
    CHECK (status IN ('draft', 'pending', 'approved', 'rejected', 'cancelled'));

ALTER TABLE employee_requests
    ADD COLUMN IF NOT EXISTS decided_by UUID REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS decided_at TIMESTAMP,
    ADD COLUMN IF NOT EXISTS decision_note TEXT;

ALTER TABLE employee_requests
    ADD CONSTRAINT employee_requests_status_check
    CHECK (status IN ('draft', 'pending', 'approved', 'rejected', 'cancelled'));
