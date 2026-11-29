CREATE TABLE IF NOT EXISTS shifts (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    start_min INT NOT NULL CHECK (start_min BETWEEN 0 AND 1439),
    end_min INT NOT NULL CHECK (end_min BETWEEN 1 AND 1439),
    grace_min INT NOT NULL DEFAULT 10 CHECK (grace_min BETWEEN 0 AND 120),
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (company_id, name),
    CHECK (end_min > start_min)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_shift_default ON shifts(company_id) WHERE is_default;

CREATE TABLE IF NOT EXISTS shift_assignments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    shift_id UUID NOT NULL REFERENCES shifts(id) ON DELETE RESTRICT,
    effective_from DATE NOT NULL,
    UNIQUE (company_id, employee_external_id, effective_from)
);

CREATE TABLE IF NOT EXISTS attendance_records (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    work_date DATE NOT NULL,
    clock_in TIMESTAMP WITH TIME ZONE,
    clock_out TIMESTAMP WITH TIME ZONE,
    late_minutes INT NOT NULL DEFAULT 0,
    early_leave_minutes INT NOT NULL DEFAULT 0,
    source VARCHAR(12) NOT NULL DEFAULT 'self' CHECK (source IN ('self', 'correction')),
    note TEXT,
    corrected_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, employee_external_id, work_date),
    CHECK (clock_out IS NULL OR clock_in IS NULL OR clock_out >= clock_in)
);
CREATE INDEX IF NOT EXISTS idx_attendance_date ON attendance_records(company_id, work_date);

INSERT INTO shifts (company_id, name, start_min, end_min, grace_min, is_default)
SELECT c.id, 'Shift Reguler', 480, 1020, 10, TRUE FROM companies c
WHERE NOT EXISTS (SELECT 1 FROM shifts s WHERE s.company_id = c.id);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','attendance.view'),('Super Admin','attendance.manage'),('HR Payroll','attendance.view'),('HR Payroll','attendance.manage'),('Auditor','attendance.view')) AS p(role, permission)
  ON r.name = p.role
ON CONFLICT DO NOTHING;
