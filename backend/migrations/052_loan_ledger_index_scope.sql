-- The legacy uniqueness rule exists only for rows back-filled from deducted installments (no key, no
-- channel, no period). Manual payments carry a key and a channel, so they no longer fall under it.
DROP INDEX IF EXISTS uq_loan_ledger_legacy_payment;
CREATE UNIQUE INDEX IF NOT EXISTS uq_loan_ledger_legacy_payment
    ON loan_ledger(loan_id, component, value_date)
    WHERE payroll_period_id IS NULL AND kind = 'payment' AND idempotency_key IS NULL AND channel IS NULL;

-- One request writes several rows under one key (payment and prepayment, waiver and payment), so
-- the key is unique per kind and component, not per component alone.
DROP INDEX IF EXISTS uq_loan_ledger_idempotency;
CREATE UNIQUE INDEX IF NOT EXISTS uq_loan_ledger_idempotency
    ON loan_ledger(loan_id, idempotency_key, kind, component) WHERE idempotency_key IS NOT NULL;
