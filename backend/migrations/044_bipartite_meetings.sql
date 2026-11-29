CREATE TABLE IF NOT EXISTS bipartite_meetings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    case_number VARCHAR(100) NOT NULL,
    meeting_date DATE NOT NULL,
    agenda VARCHAR(255) NOT NULL,
    employer_reps TEXT NOT NULL,
    employee_reps TEXT NOT NULL,
    employee_external_id VARCHAR(100),
    dispute_type VARCHAR(50) NOT NULL DEFAULT 'phk',
    summary TEXT NOT NULL,
    agreement_status VARCHAR(50) NOT NULL DEFAULT 'sepakat',
    agreement_terms TEXT,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_bipartite_company ON bipartite_meetings(company_id, meeting_date);
