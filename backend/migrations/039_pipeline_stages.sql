-- The pipeline stops being a fixed list: each tenant owns its stages. A stage's kind gives it meaning (start, hired, rejected, offer ...) whatever it is called.
CREATE TABLE IF NOT EXISTS pipeline_stages (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    key VARCHAR(30) NOT NULL,
    name VARCHAR(60) NOT NULL,
    position INT NOT NULL CHECK (position >= 1),
    kind VARCHAR(10) NOT NULL CHECK (kind IN ('start', 'normal', 'interview', 'offer', 'hired', 'rejected')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (company_id, key)
);

INSERT INTO pipeline_stages (company_id, key, name, position, kind)
SELECT c.id, s.key, s.name, s.position, s.kind FROM companies c
CROSS JOIN (VALUES ('applied', 'Melamar', 1, 'start'), ('screening', 'Screening', 2, 'normal'), ('interview', 'Interview', 3, 'interview'),
                   ('offer', 'Offering', 4, 'offer'), ('hired', 'Diterima', 5, 'hired'), ('rejected', 'Ditolak', 6, 'rejected')) AS s(key, name, position, kind)
ON CONFLICT DO NOTHING;

ALTER TABLE applications DROP CONSTRAINT IF EXISTS applications_stage_check;
ALTER TABLE pipeline_stage_rules DROP CONSTRAINT IF EXISTS pipeline_stage_rules_stage_check;
ALTER TABLE applications DROP CONSTRAINT IF EXISTS applications_stage_fk;
ALTER TABLE applications ADD CONSTRAINT applications_stage_fk FOREIGN KEY (company_id, stage) REFERENCES pipeline_stages(company_id, key);
