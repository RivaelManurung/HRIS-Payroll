-- Standard identity data plus tenant-defined custom fields. NIK and KK are encrypted; NIK also has a hash for uniqueness.

CREATE TABLE IF NOT EXISTS employee_profiles (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    nickname VARCHAR(100),
    gender VARCHAR(10) CHECK (gender IN ('male', 'female')),
    birth_place VARCHAR(100),
    birth_date DATE,
    religion VARCHAR(20),
    marital_status VARCHAR(20),
    nationality VARCHAR(50),
    nik_enc TEXT,
    nik_hash VARCHAR(64),
    kk_enc TEXT,
    personal_email VARCHAR(255),
    phone VARCHAR(20),
    address TEXT,
    city VARCHAR(100),
    province VARCHAR(100),
    postal_code VARCHAR(10),
    domicile_address TEXT,
    emergency_name VARCHAR(150),
    emergency_relation VARCHAR(50),
    emergency_phone VARCHAR(20),
    education_level VARCHAR(10),
    education_institution VARCHAR(150),
    education_major VARCHAR(150),
    custom JSONB NOT NULL DEFAULT '{}',
    updated_by UUID REFERENCES users(id),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, employee_external_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_profile_nik ON employee_profiles(company_id, nik_hash) WHERE nik_hash IS NOT NULL;

CREATE TABLE IF NOT EXISTS custom_field_defs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    entity VARCHAR(20) NOT NULL DEFAULT 'employee',
    key VARCHAR(40) NOT NULL,
    label VARCHAR(100) NOT NULL,
    field_type VARCHAR(10) NOT NULL CHECK (field_type IN ('text', 'number', 'date', 'select', 'boolean')),
    options JSONB NOT NULL DEFAULT '[]',
    is_required BOOLEAN NOT NULL DEFAULT FALSE,
    is_sensitive BOOLEAN NOT NULL DEFAULT FALSE,
    section VARCHAR(60) NOT NULL DEFAULT 'Data tambahan',
    position INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (company_id, entity, key)
);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','fields.manage'),('HR Payroll','fields.manage')) AS p(role, permission) ON r.name = p.role
ON CONFLICT DO NOTHING;
