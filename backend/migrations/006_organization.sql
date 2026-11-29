-- Departments and offices as real entities, linked from the employee base pool.

CREATE TABLE IF NOT EXISTS departments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code VARCHAR(30),
    name VARCHAR(150) NOT NULL,
    parent_id UUID REFERENCES departments(id) ON DELETE RESTRICT,
    head_external_id VARCHAR(100),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name),
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_departments_code ON departments(company_id, code) WHERE code IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_departments_parent ON departments(parent_id);

CREATE TABLE IF NOT EXISTS offices (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code VARCHAR(30),
    name VARCHAR(150) NOT NULL,
    city VARCHAR(100),
    address TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_offices_code ON offices(company_id, code) WHERE code IS NOT NULL;

ALTER TABLE employee_snapshots
    ADD COLUMN IF NOT EXISTS department_id UUID REFERENCES departments(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS office_id UUID REFERENCES offices(id) ON DELETE RESTRICT;
CREATE INDEX IF NOT EXISTS idx_emp_snap_department ON employee_snapshots(department_id);
CREATE INDEX IF NOT EXISTS idx_emp_snap_office ON employee_snapshots(office_id);

-- One base-pool row per employee; period snapshots keep their own rows.
CREATE UNIQUE INDEX IF NOT EXISTS uq_employee_pool ON employee_snapshots(company_id, employee_external_id) WHERE period_id IS NULL;

INSERT INTO departments (company_id, name)
SELECT DISTINCT company_id, department FROM employee_snapshots
WHERE department IS NOT NULL AND department <> ''
ON CONFLICT (company_id, name) DO NOTHING;

UPDATE employee_snapshots e SET department_id = d.id
FROM departments d
WHERE d.company_id = e.company_id AND d.name = e.department AND e.department_id IS NULL;

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','employees.manage'),('Super Admin','organization.view'),('Super Admin','organization.manage'),
    ('HR Payroll','employees.manage'),('HR Payroll','organization.view'),('HR Payroll','organization.manage'),
    ('Finance','organization.view'),('Approver','organization.view'),('Auditor','organization.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
