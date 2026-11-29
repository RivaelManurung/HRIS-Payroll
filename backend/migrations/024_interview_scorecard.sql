CREATE TABLE IF NOT EXISTS interview_criteria (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(80) NOT NULL,
    position INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (company_id, name)
);

ALTER TABLE interviews DROP CONSTRAINT IF EXISTS interviews_score_check;
ALTER TABLE interviews ALTER COLUMN score TYPE NUMERIC(3,2);
ALTER TABLE interviews ADD CONSTRAINT interviews_score_check CHECK (score IS NULL OR score BETWEEN 1 AND 5);
ALTER TABLE interviews ADD COLUMN IF NOT EXISTS scores JSONB;
ALTER TABLE interviews ADD COLUMN IF NOT EXISTS recommendation VARCHAR(10) CHECK (recommendation IN ('proceed', 'consider', 'reject'));

INSERT INTO interview_criteria (company_id, name, position)
SELECT c.id, k.name, k.pos FROM companies c
CROSS JOIN (VALUES ('Kompetensi teknis', 1), ('Komunikasi', 2), ('Pemecahan masalah', 3), ('Kerja sama tim', 4), ('Kecocokan budaya', 5)) AS k(name, pos)
ON CONFLICT DO NOTHING;
