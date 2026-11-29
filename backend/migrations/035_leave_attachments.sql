CREATE TABLE IF NOT EXISTS leave_attachments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    filename VARCHAR(200) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size_bytes INT NOT NULL CHECK (size_bytes BETWEEN 1 AND 5242880),
    data BYTEA NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE leave_requests ADD COLUMN IF NOT EXISTS attachment_id UUID REFERENCES leave_attachments(id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_leave_attachment_once ON leave_requests(attachment_id) WHERE attachment_id IS NOT NULL;
