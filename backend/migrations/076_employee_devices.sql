-- Lightweight device binding: a salted digest of a random id the browser keeps, not a hardware fingerprint.
CREATE TABLE IF NOT EXISTS employee_devices (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    device_hash VARCHAR(64) NOT NULL,
    label VARCHAR(160) NOT NULL DEFAULT '',
    status VARCHAR(8) NOT NULL DEFAULT 'bound' CHECK (status IN ('bound', 'revoked')),
    first_seen TIMESTAMP WITH TIME ZONE NOT NULL,
    last_seen TIMESTAMP WITH TIME ZONE NOT NULL,
    UNIQUE (company_id, employee_external_id, device_hash)
);
