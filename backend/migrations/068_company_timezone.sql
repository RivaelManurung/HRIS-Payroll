-- IANA zone of the company; validated with time.LoadLocation in the handler, the CHECK only bounds the length.
ALTER TABLE companies ADD COLUMN IF NOT EXISTS timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta';
ALTER TABLE companies DROP CONSTRAINT IF EXISTS companies_timezone_check;
ALTER TABLE companies ADD CONSTRAINT companies_timezone_check CHECK (char_length(timezone) BETWEEN 3 AND 64);
