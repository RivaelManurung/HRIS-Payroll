ALTER TABLE kpi_cycles ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id);
ALTER TABLE kpi_assignments ADD COLUMN IF NOT EXISTS calibrated_score NUMERIC(5, 2) CHECK (calibrated_score BETWEEN 0 AND 100);
ALTER TABLE kpi_assignments ADD COLUMN IF NOT EXISTS calibration_reason TEXT;
ALTER TABLE kpi_assignments ADD COLUMN IF NOT EXISTS calibrated_by UUID REFERENCES users(id);
ALTER TABLE kpi_results ADD COLUMN IF NOT EXISTS final_score NUMERIC(5, 2);
ALTER TABLE kpi_results ADD COLUMN IF NOT EXISTS penalty_points NUMERIC(5, 2) NOT NULL DEFAULT 0;
ALTER TABLE kpi_results ADD COLUMN IF NOT EXISTS penalty_detail TEXT;
ALTER TABLE kpi_results ADD COLUMN IF NOT EXISTS bonus_blocked BOOLEAN NOT NULL DEFAULT FALSE;

DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'kpi_cycles_status_check') THEN
    ALTER TABLE kpi_cycles ADD CONSTRAINT kpi_cycles_status_check CHECK (status IN ('setup', 'self_assessment', 'supervisor_review', 'calibration', 'finalized'));
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'kpi_assignments_status_check') THEN
    ALTER TABLE kpi_assignments ADD CONSTRAINT kpi_assignments_status_check CHECK (status IN ('assigned', 'self_done', 'reviewed', 'finalized'));
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'kpi_scores_range_check') THEN
    ALTER TABLE kpi_scores ADD CONSTRAINT kpi_scores_range_check CHECK (self_score BETWEEN 0 AND 100 AND supervisor_score BETWEEN 0 AND 100);
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_kpi_assignments_employee ON kpi_assignments(employee_external_id);
CREATE INDEX IF NOT EXISTS idx_kpi_scores_assignment ON kpi_scores(assignment_id);

CREATE TABLE IF NOT EXISTS kpi_penalty_rules (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    kind VARCHAR(10) NOT NULL CHECK (kind IN ('verbal', 'sp1', 'sp2', 'sp3')),
    points NUMERIC(5, 2) NOT NULL CHECK (points BETWEEN 0 AND 100),
    blocks_bonus BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (company_id, kind)
);

INSERT INTO kpi_penalty_rules (company_id, kind, points, blocks_bonus)
SELECT c.id, v.kind, v.points, v.blocks FROM companies c
CROSS JOIN (VALUES ('verbal', 2, FALSE), ('sp1', 5, FALSE), ('sp2', 10, TRUE), ('sp3', 20, TRUE)) AS v(kind, points, blocks)
ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION kpi_results_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'hasil KPI yang sudah difinalkan tidak dapat diubah atau dihapus';
END $$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS kpi_results_guard ON kpi_results;
CREATE TRIGGER kpi_results_guard BEFORE UPDATE OR DELETE ON kpi_results FOR EACH ROW EXECUTE FUNCTION kpi_results_append_only();
DROP TRIGGER IF EXISTS kpi_results_no_truncate ON kpi_results;
CREATE TRIGGER kpi_results_no_truncate BEFORE TRUNCATE ON kpi_results FOR EACH STATEMENT EXECUTE FUNCTION kpi_results_append_only();

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','kpi.manage'),('HR Payroll','kpi.manage')) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
