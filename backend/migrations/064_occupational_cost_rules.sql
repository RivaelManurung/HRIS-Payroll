-- DYN-04: biaya jabatan becomes an effective-dated rule set like TER/Pasal 17/PTKP/BPJS, so the December
-- reconciliation and the bukti potong read one source. Seed = the values previously hardcoded in Go (5%, Rp 500,000 per month,
-- Rp 6,000,000 per year), effective with the other 2024 rule versions.
CREATE TABLE IF NOT EXISTS occupational_cost_rules (
  effective_start date PRIMARY KEY,
  rate            numeric(6,4) NOT NULL CHECK (rate > 0 AND rate <= 1),
  monthly_cap     bigint       NOT NULL CHECK (monthly_cap > 0),
  annual_cap      bigint       NOT NULL CHECK (annual_cap > 0),
  created_at      timestamptz  NOT NULL DEFAULT now()
);

INSERT INTO occupational_cost_rules (effective_start, rate, monthly_cap, annual_cap)
VALUES ('2024-01-01', 0.05, 500000, 6000000)
ON CONFLICT (effective_start) DO NOTHING;

DROP TRIGGER IF EXISTS occupational_cost_rules_guard ON occupational_cost_rules;
CREATE TRIGGER occupational_cost_rules_guard BEFORE UPDATE OR DELETE ON occupational_cost_rules
  FOR EACH ROW EXECUTE FUNCTION rule_tables_append_only();
DROP TRIGGER IF EXISTS occupational_cost_rules_no_truncate ON occupational_cost_rules;
CREATE TRIGGER occupational_cost_rules_no_truncate BEFORE TRUNCATE ON occupational_cost_rules
  FOR EACH STATEMENT EXECUTE FUNCTION rule_tables_append_only();
