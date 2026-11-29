CREATE TABLE IF NOT EXISTS scheduled_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    dataset VARCHAR(50) NOT NULL,
    columns_json JSONB NOT NULL DEFAULT '[]',
    format VARCHAR(10) NOT NULL DEFAULT 'xlsx',
    frequency VARCHAR(20) NOT NULL DEFAULT 'monthly', -- weekly, monthly, quarterly
    day_of_month INT DEFAULT 1,
    recipients VARCHAR(255) DEFAULT '',
    is_active BOOLEAN DEFAULT TRUE,
    last_run_at TIMESTAMP WITH TIME ZONE,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_scheduled_reports_company ON scheduled_reports(company_id, is_active);
