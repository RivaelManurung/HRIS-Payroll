CREATE TABLE IF NOT EXISTS approval_workflows (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    kind VARCHAR(12) NOT NULL CHECK (kind IN ('requisition', 'offer')),
    name VARCHAR(100) NOT NULL,
    department_id UUID REFERENCES departments(id) ON DELETE RESTRICT,
    min_amount BIGINT NOT NULL DEFAULT 0 CHECK (min_amount >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name)
);

CREATE TABLE IF NOT EXISTS approval_workflow_steps (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workflow_id UUID NOT NULL REFERENCES approval_workflows(id) ON DELETE CASCADE,
    position INT NOT NULL CHECK (position >= 1),
    approver_type VARCHAR(6) NOT NULL CHECK (approver_type IN ('role', 'user')),
    role_id UUID REFERENCES roles(id) ON DELETE RESTRICT,
    user_id UUID REFERENCES users(id) ON DELETE RESTRICT,
    label VARCHAR(100) NOT NULL,
    UNIQUE (workflow_id, position),
    CHECK ((approver_type = 'role' AND role_id IS NOT NULL AND user_id IS NULL) OR (approver_type = 'user' AND user_id IS NOT NULL AND role_id IS NULL))
);

-- A submitted record copies its chain, so editing a workflow never changes approvals already in flight.
CREATE TABLE IF NOT EXISTS recruitment_approvals (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    kind VARCHAR(12) NOT NULL,
    record_id UUID NOT NULL,
    position INT NOT NULL,
    approver_type VARCHAR(6) NOT NULL,
    role_id UUID REFERENCES roles(id),
    user_id UUID REFERENCES users(id),
    label VARCHAR(100) NOT NULL,
    status VARCHAR(10) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by UUID REFERENCES users(id),
    decided_at TIMESTAMP WITH TIME ZONE,
    note TEXT,
    UNIQUE (kind, record_id, position)
);
CREATE INDEX IF NOT EXISTS idx_recruit_approvals_record ON recruitment_approvals(kind, record_id);

ALTER TABLE offers ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id);
