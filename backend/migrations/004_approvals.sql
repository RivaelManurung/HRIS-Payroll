-- DB-level backstops for the approval flow.

ALTER TABLE employee_requests ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(64);

CREATE UNIQUE INDEX IF NOT EXISTS uq_employee_requests_idem
    ON employee_requests(company_id, employee_external_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

-- A leave request can consume balance only once.
CREATE UNIQUE INDEX IF NOT EXISTS uq_leave_ledger_usage_ref
    ON leave_balance_ledgers(reference_id)
    WHERE transaction_type = 'usage';

CREATE INDEX IF NOT EXISTS idx_leave_requests_emp ON leave_requests(company_id, employee_external_id, status);
CREATE INDEX IF NOT EXISTS idx_employee_requests_emp ON employee_requests(company_id, employee_external_id, status);
CREATE INDEX IF NOT EXISTS idx_supervisor_mappings_sup ON supervisor_mappings(company_id, supervisor_external_id);
