-- Offboarding cases with a checklist copied from per-company templates.

CREATE TABLE IF NOT EXISTS offboarding_task_templates (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    position INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS offboardings (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('resign', 'termination', 'contract_end', 'retirement', 'other')),
    last_working_date DATE NOT NULL,
    reason TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'completed', 'cancelled')),
    created_by UUID REFERENCES users(id),
    completed_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
-- One open case per employee.
CREATE UNIQUE INDEX IF NOT EXISTS uq_offboarding_open ON offboardings(company_id, employee_external_id) WHERE status = 'in_progress';

CREATE TABLE IF NOT EXISTS offboarding_tasks (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    offboarding_id UUID NOT NULL REFERENCES offboardings(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    position INT NOT NULL DEFAULT 0,
    done BOOLEAN NOT NULL DEFAULT FALSE,
    done_by UUID REFERENCES users(id),
    done_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_offboarding_tasks ON offboarding_tasks(offboarding_id, position);

INSERT INTO offboarding_task_templates (company_id, title, position)
SELECT c.id, t.title, t.position FROM companies c
CROSS JOIN (VALUES
    ('Serah terima pekerjaan', 1), ('Pengembalian aset perusahaan', 2), ('Pencabutan akses sistem dan email', 3),
    ('Exit interview', 4), ('Penyelesaian pinjaman dan kewajiban', 5), ('Perhitungan hak: sisa cuti dan lainnya', 6)
) AS t(title, position)
WHERE NOT EXISTS (SELECT 1 FROM offboarding_task_templates x WHERE x.company_id = c.id);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES
    ('Super Admin','offboarding.view'),('Super Admin','offboarding.manage'),
    ('HR Payroll','offboarding.view'),('HR Payroll','offboarding.manage'),
    ('Auditor','offboarding.view')
) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
