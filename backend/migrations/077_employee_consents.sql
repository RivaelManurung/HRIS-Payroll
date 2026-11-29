-- Consent to attendance evidence (UU 27/2022). notice_version is a digest of the notice text, so editing the text asks again.
CREATE TABLE IF NOT EXISTS employee_consents (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    kind VARCHAR(40) NOT NULL CHECK (kind IN ('attendance_evidence')),
    notice_version VARCHAR(64) NOT NULL,
    accepted_at TIMESTAMP WITH TIME ZONE NOT NULL,
    ip VARCHAR(64),
    UNIQUE (company_id, employee_external_id, kind, notice_version)
);
