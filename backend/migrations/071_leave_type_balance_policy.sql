-- Per leave type: whether the balance may go below zero (and how far) and how the balance is kept.
-- 'unlimited' types (sick leave with a doctor's note) never read or write the ledger.
ALTER TABLE leave_types
    ADD COLUMN IF NOT EXISTS allow_negative BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS max_negative NUMERIC(6,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS balance_mode VARCHAR(20) NOT NULL DEFAULT 'accrual';

ALTER TABLE leave_types DROP CONSTRAINT IF EXISTS leave_types_max_negative_check;
ALTER TABLE leave_types ADD CONSTRAINT leave_types_max_negative_check CHECK (max_negative >= 0);
ALTER TABLE leave_types DROP CONSTRAINT IF EXISTS leave_types_balance_mode_check;
ALTER TABLE leave_types ADD CONSTRAINT leave_types_balance_mode_check CHECK (balance_mode IN ('accrual', 'annual_grant', 'unlimited'));

-- Configuration, not history: the seeded sick leave never receives an accrual, so it is unlimited.
UPDATE leave_types SET balance_mode = 'unlimited' WHERE code = 'SICK' AND balance_mode = 'accrual';
