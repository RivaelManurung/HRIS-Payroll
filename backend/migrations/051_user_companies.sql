-- Per-company membership. users.company_id stays the home company (implicit membership);
-- rows here grant access to additional companies, optionally with a different role there.
CREATE TABLE IF NOT EXISTS user_companies (
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    role_id    UUID REFERENCES roles(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, company_id)
);

CREATE INDEX IF NOT EXISTS idx_user_companies_company ON user_companies(company_id);

INSERT INTO user_companies (user_id, company_id)
SELECT id, company_id FROM users
ON CONFLICT DO NOTHING;
