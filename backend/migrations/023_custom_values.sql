CREATE TABLE IF NOT EXISTS custom_field_values (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    entity VARCHAR(20) NOT NULL,
    record_id UUID NOT NULL,
    values JSONB NOT NULL DEFAULT '{}',
    updated_by UUID REFERENCES users(id),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, entity, record_id)
);
