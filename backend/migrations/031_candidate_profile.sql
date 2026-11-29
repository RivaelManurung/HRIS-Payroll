ALTER TABLE candidates
    ADD COLUMN IF NOT EXISTS gender VARCHAR(10) CHECK (gender IN ('male', 'female')),
    ADD COLUMN IF NOT EXISTS birth_date DATE,
    ADD COLUMN IF NOT EXISTS city VARCHAR(100),
    ADD COLUMN IF NOT EXISTS education_level VARCHAR(10),
    ADD COLUMN IF NOT EXISTS institution VARCHAR(150),
    ADD COLUMN IF NOT EXISTS major VARCHAR(150),
    ADD COLUMN IF NOT EXISTS current_company VARCHAR(150),
    ADD COLUMN IF NOT EXISTS current_title VARCHAR(150),
    ADD COLUMN IF NOT EXISTS years_experience INT CHECK (years_experience IS NULL OR years_experience BETWEEN 0 AND 60),
    ADD COLUMN IF NOT EXISTS expected_salary BIGINT CHECK (expected_salary IS NULL OR expected_salary >= 0),
    ADD COLUMN IF NOT EXISTS notice_days INT CHECK (notice_days IS NULL OR notice_days BETWEEN 0 AND 365),
    ADD COLUMN IF NOT EXISTS skills TEXT,
    ADD COLUMN IF NOT EXISTS linkedin_url VARCHAR(300),
    ADD COLUMN IF NOT EXISTS portfolio_url VARCHAR(300);

-- Uploaded files are history: a new CV is a new row, the newest of a kind is the current one.
CREATE TABLE IF NOT EXISTS candidate_documents (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    candidate_id UUID NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    kind VARCHAR(10) NOT NULL CHECK (kind IN ('cv', 'portfolio', 'other')),
    filename VARCHAR(200) NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size_bytes INT NOT NULL CHECK (size_bytes BETWEEN 1 AND 5242880),
    data BYTEA NOT NULL,
    uploaded_by UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_candidate_docs ON candidate_documents(candidate_id, kind, created_at DESC);

ALTER TABLE interviews ADD COLUMN IF NOT EXISTS interviewer_user_id UUID REFERENCES users(id);

INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission FROM roles r
JOIN (VALUES ('Super Admin','recruitment.interview'),('HR Payroll','recruitment.interview'),('Supervisor','recruitment.interview'),('Finance','recruitment.interview')) AS p(role, permission)
  ON r.name = p.role
ON CONFLICT DO NOTHING;
