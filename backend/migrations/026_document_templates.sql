CREATE TABLE IF NOT EXISTS document_templates (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    kind VARCHAR(30) NOT NULL,
    active_version INT NOT NULL DEFAULT 1,
    UNIQUE (company_id, kind)
);

CREATE TABLE IF NOT EXISTS document_template_versions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    template_id UUID NOT NULL REFERENCES document_templates(id) ON DELETE CASCADE,
    version INT NOT NULL,
    body TEXT NOT NULL,
    signer_name VARCHAR(150) NOT NULL,
    signer_title VARCHAR(150) NOT NULL,
    valid_days INT NOT NULL DEFAULT 7 CHECK (valid_days BETWEEN 1 AND 60),
    letterhead BYTEA,
    letterhead_type VARCHAR(20),
    change_note TEXT NOT NULL,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (template_id, version),
    CHECK (letterhead IS NULL OR octet_length(letterhead) <= 1048576)
);

-- Versions are history: only new rows are allowed. Rolling back changes document_templates.active_version.
CREATE OR REPLACE FUNCTION forbid_version_change() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'Versi templat tidak dapat diubah atau dihapus';
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS trg_versions_immutable ON document_template_versions;
CREATE TRIGGER trg_versions_immutable BEFORE UPDATE OR DELETE ON document_template_versions FOR EACH ROW EXECUTE FUNCTION forbid_version_change();
DROP TRIGGER IF EXISTS trg_versions_no_truncate ON document_template_versions;
CREATE TRIGGER trg_versions_no_truncate BEFORE TRUNCATE ON document_template_versions FOR EACH STATEMENT EXECUTE FUNCTION forbid_version_change();

INSERT INTO document_templates (company_id, kind)
SELECT c.id, k FROM companies c CROSS JOIN (VALUES ('offer_letter'), ('warning_letter'), ('employment_certificate')) AS t(k)
ON CONFLICT DO NOTHING;

INSERT INTO document_template_versions (template_id, version, body, signer_name, signer_title, valid_days, change_note)
SELECT t.id, 1, COALESCE(o.body, ''), COALESCE(o.signer_name, 'Direktur Sumber Daya Manusia'), COALESCE(o.signer_title, 'HR Manager'), COALESCE(o.valid_days, 7), 'Versi awal'
FROM document_templates t LEFT JOIN offer_letter_templates o ON o.company_id = t.company_id AND t.kind = 'offer_letter'
WHERE NOT EXISTS (SELECT 1 FROM document_template_versions v WHERE v.template_id = t.id);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','templates.view'),('Super Admin','templates.manage'),('HR Payroll','templates.view'),('HR Payroll','templates.manage'),('Auditor','templates.view')) AS p(role, permission)
  ON r.name = p.role
ON CONFLICT DO NOTHING;
