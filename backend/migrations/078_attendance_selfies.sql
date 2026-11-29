-- Selfie files live on the private disk; this table is the opaque reference a clock request carries.
-- storage_path is cleared (and purged_at set) by the retention tool; the row stays so events keep a valid reference.
CREATE TABLE IF NOT EXISTS attendance_selfies (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    storage_path TEXT,
    content_type VARCHAR(20) NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    size_bytes INT NOT NULL CHECK (size_bytes > 0),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    used_at TIMESTAMP WITH TIME ZONE,
    purged_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_attendance_selfies_retention ON attendance_selfies(company_id, created_at) WHERE purged_at IS NULL;
