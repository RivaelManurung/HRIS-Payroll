-- Attendance-based payroll rules (late / early leave deductions, attendance allowances) are effective-dated per company.
-- A version is one header row plus the rule rows that share its effective_start; an empty version switches every rule off
-- from that date. Rows are append-only like the statutory rule tables (migration 059).
CREATE TABLE IF NOT EXISTS attendance_rule_versions (
    company_id      UUID        NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    effective_start DATE        NOT NULL,
    created_by      UUID        REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, effective_start)
);

CREATE TABLE IF NOT EXISTS attendance_deduction_rules (
    id              UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id      UUID        NOT NULL,
    effective_start DATE        NOT NULL,
    kind            VARCHAR(12) NOT NULL CHECK (kind IN ('late', 'early_leave', 'absent')),
    method          VARCHAR(24) NOT NULL CHECK (method IN ('fixed_per_incident', 'per_minute', 'percent_of_daily_wage')),
    value           BIGINT      NOT NULL CHECK (value >= 0 AND value <= 999999999999),
    grace_minutes   INT         NOT NULL DEFAULT 0 CHECK (grace_minutes BETWEEN 0 AND 240),
    monthly_cap     BIGINT      CHECK (monthly_cap IS NULL OR (monthly_cap >= 0 AND monthly_cap <= 999999999999)),
    created_by      UUID        REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (company_id, effective_start) REFERENCES attendance_rule_versions (company_id, effective_start) ON DELETE RESTRICT,
    UNIQUE (company_id, effective_start, kind),
    -- percent_of_daily_wage stores basis points of one day's wage per incident; 10000 = 100%.
    CHECK (method <> 'percent_of_daily_wage' OR value <= 10000)
);

CREATE TABLE IF NOT EXISTS attendance_allowance_rules (
    id              UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id      UUID        NOT NULL,
    effective_start DATE        NOT NULL,
    name            VARCHAR(100) NOT NULL CHECK (char_length(btrim(name)) >= 1),
    amount          BIGINT      NOT NULL CHECK (amount > 0 AND amount <= 999999999999),
    applies_to      VARCHAR(12) NOT NULL CHECK (applies_to IN ('present_day', 'on_time_day')),
    created_by      UUID        REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (company_id, effective_start) REFERENCES attendance_rule_versions (company_id, effective_start) ON DELETE RESTRICT,
    UNIQUE (company_id, effective_start, name)
);

DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['attendance_rule_versions', 'attendance_deduction_rules', 'attendance_allowance_rules'] LOOP
    EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', t || '_guard', t);
    EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION rule_tables_append_only()', t || '_guard', t);
    EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', t || '_no_truncate', t);
    EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION rule_tables_append_only()', t || '_no_truncate', t);
  END LOOP;
END $$;

CREATE INDEX IF NOT EXISTS idx_attendance_deduction_rules_created_by ON attendance_deduction_rules (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_attendance_allowance_rules_created_by ON attendance_allowance_rules (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_attendance_rule_versions_created_by ON attendance_rule_versions (created_by) WHERE created_by IS NOT NULL;
