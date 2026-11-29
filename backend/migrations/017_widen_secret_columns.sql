-- Encrypted values are longer than the plaintext the columns were sized for.
ALTER TABLE employee_snapshots ALTER COLUMN npwp TYPE TEXT;
ALTER TABLE employee_snapshots ALTER COLUMN bank_account_no TYPE TEXT;
