-- DYN-01/02: statutory rule tables become effective-dated and immutable. A version is the set of rows sharing an
-- effective_start; the engine picks the latest version whose effective_start is on or before the period end date.
-- A correction is a new version with a later effective_start, never an edit (the guard below blocks UPDATE/DELETE/TRUNCATE).
ALTER TABLE ptkp_values DROP CONSTRAINT IF EXISTS ptkp_values_status_code_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_ptkp_values_version ON ptkp_values (status_code, effective_start);
CREATE UNIQUE INDEX IF NOT EXISTS uq_ter_rates_version ON ter_rates (category, min_gross, effective_start);
CREATE UNIQUE INDEX IF NOT EXISTS uq_pph21_brackets_version ON pph21_brackets (layer, effective_start);
CREATE UNIQUE INDEX IF NOT EXISTS uq_bpjs_rules_version ON bpjs_rules (effective_start);

CREATE OR REPLACE FUNCTION rule_tables_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION '% bersifat riwayat aturan; tambahkan versi baru dengan tanggal efektif, jangan ubah atau hapus', TG_TABLE_NAME;
END $$ LANGUAGE plpgsql;

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['ter_rates', 'pph21_brackets', 'ptkp_values', 'bpjs_rules'] LOOP
    EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', t || '_guard', t);
    EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION rule_tables_append_only()', t || '_guard', t);
    EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', t || '_no_truncate', t);
    EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION rule_tables_append_only()', t || '_no_truncate', t);
  END LOOP;
END $$;

-- DYN-02: bpjs_rules is now the only BPJS source. A company keeps one choice, its JKK risk class. A stored
-- bpjs.jkk_employer_rate that equals a class rate is carried over; any other stored bpjs.* override stops applying
-- (reported below) because the company copy of the rates is retired.
INSERT INTO company_settings (company_id, key, value)
SELECT cs.company_id, 'bpjs.jkk_risk_class', to_jsonb(c.class)
FROM company_settings cs
JOIN (VALUES (1, 0.24), (2, 0.54), (3, 0.89), (4, 1.27), (5, 1.74)) AS c(class, pct)
  ON c.pct = (cs.value #>> '{}')::numeric
WHERE cs.key = 'bpjs.jkk_employer_rate'
ON CONFLICT (company_id, key) DO NOTHING;

DO $$
DECLARE n int;
BEGIN
  SELECT count(*) INTO n FROM company_settings WHERE key LIKE 'bpjs.%' AND key <> 'bpjs.jkk_risk_class';
  IF n > 0 THEN
    RAISE NOTICE 'DYN-02: % stored bpjs.* company overrides are no longer read; review them against bpjs_rules before the next payroll run', n;
  END IF;
END $$;
