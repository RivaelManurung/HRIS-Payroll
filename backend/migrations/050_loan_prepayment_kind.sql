-- A principal prepayment is kept apart from installment payments: the rebuilt schedule already
-- covers only the principal that is left, so counting it again would mark new installments paid.
ALTER TABLE loan_ledger DROP CONSTRAINT IF EXISTS loan_ledger_kind_check;
ALTER TABLE loan_ledger ADD CONSTRAINT loan_ledger_kind_check CHECK (kind IN ('disbursement', 'payment', 'reversal', 'waiver', 'writeoff', 'prepayment'));
