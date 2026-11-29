ALTER TABLE loan_products ADD COLUMN IF NOT EXISTS early_repayment VARCHAR(16) NOT NULL DEFAULT 'KEEP_INTEREST';
ALTER TABLE loan_products DROP CONSTRAINT IF EXISTS loan_products_early_repayment_check;
ALTER TABLE loan_products ADD CONSTRAINT loan_products_early_repayment_check CHECK (early_repayment IN ('KEEP_INTEREST', 'RECALCULATE'));
