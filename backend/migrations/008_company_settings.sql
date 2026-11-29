-- Adjustable parameters. Valid keys and ranges live in the settings registry (internal/domain/settings).

CREATE TABLE IF NOT EXISTS company_settings (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    key VARCHAR(100) NOT NULL,
    value JSONB NOT NULL,
    updated_by UUID REFERENCES users(id),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, key)
);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES ('Super Admin','settings.manage'),('HR Payroll','settings.manage')) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
