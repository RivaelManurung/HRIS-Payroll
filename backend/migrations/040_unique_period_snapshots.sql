-- One snapshot of an employee per payroll period. Recalculating used to add another copy each time, multiplying every employee's pay.
-- A period that already holds duplicates must be corrected by hand first, so the constraint is only created when the data is clean.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM employee_snapshots WHERE period_id IS NOT NULL GROUP BY company_id, employee_external_id, period_id HAVING COUNT(*) > 1) THEN
        RAISE NOTICE 'employee_snapshots has duplicate per-period rows; unique index NOT created. Fix the affected periods, then rerun this migration.';
    ELSE
        CREATE UNIQUE INDEX IF NOT EXISTS uq_snapshot_per_period ON employee_snapshots(company_id, employee_external_id, period_id) WHERE period_id IS NOT NULL;
    END IF;
END $$;
