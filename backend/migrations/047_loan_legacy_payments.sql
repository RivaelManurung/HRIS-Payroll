-- Legacy installments were marked deducted without a payroll period; they still count as paid.
CREATE UNIQUE INDEX IF NOT EXISTS uq_loan_ledger_legacy_payment
    ON loan_ledger(loan_id, component, value_date)
    WHERE payroll_period_id IS NULL AND kind = 'payment';

CREATE OR REPLACE FUNCTION loan_backfill_ledger() RETURNS void AS $$
BEGIN
  INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date)
  SELECT l.id, 'disbursement', 'principal', l.principal, l.start_month
  FROM loans l
  WHERE NOT EXISTS (SELECT 1 FROM loan_ledger x WHERE x.loan_id = l.id AND x.kind = 'disbursement');

  INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date, payroll_period_id)
  SELECT i.loan_id, 'payment', c.component, SUM(c.amount), MAX(i.deducted_at)::date, i.payroll_period_id
  FROM loan_installments i
  CROSS JOIN LATERAL (VALUES ('principal', i.principal_amount), ('interest', i.interest_amount)) AS c(component, amount)
  WHERE i.status = 'deducted' AND i.payroll_period_id IS NOT NULL AND c.amount > 0
  GROUP BY i.loan_id, i.payroll_period_id, c.component
  ON CONFLICT DO NOTHING;

  INSERT INTO loan_ledger (loan_id, kind, component, amount, value_date)
  SELECT i.loan_id, 'payment', c.component, SUM(c.amount), COALESCE(MAX(i.deducted_at)::date, i.due_month)
  FROM loan_installments i
  CROSS JOIN LATERAL (VALUES ('principal', i.principal_amount), ('interest', i.interest_amount)) AS c(component, amount)
  WHERE i.status = 'deducted' AND i.payroll_period_id IS NULL AND c.amount > 0
  GROUP BY i.loan_id, i.due_month, c.component
  ON CONFLICT DO NOTHING;
END $$ LANGUAGE plpgsql;
SELECT loan_backfill_ledger();
