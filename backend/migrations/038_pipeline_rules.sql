-- Who moved a candidate, when, and with which note: append-only history of every stage change.
CREATE TABLE IF NOT EXISTS application_events (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    from_stage VARCHAR(20),
    to_stage VARCHAR(20) NOT NULL,
    note TEXT,
    actor_id UUID REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_application_events ON application_events(application_id, created_at);

-- Per tenant: is a note asked when a candidate enters a stage, and how long must it be.
CREATE TABLE IF NOT EXISTS pipeline_stage_rules (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    stage VARCHAR(20) NOT NULL CHECK (stage IN ('applied', 'screening', 'interview', 'offer', 'hired', 'rejected')),
    note_mode VARCHAR(8) NOT NULL CHECK (note_mode IN ('none', 'optional', 'required')),
    min_length INT NOT NULL DEFAULT 10 CHECK (min_length BETWEEN 3 AND 500),
    updated_by UUID REFERENCES users(id),
    PRIMARY KEY (company_id, stage)
);

-- Per tenant and stage: who may move a candidate into it. No rows means anyone holding recruitment.manage.
CREATE TABLE IF NOT EXISTS pipeline_stage_actors (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    stage VARCHAR(20) NOT NULL,
    actor_type VARCHAR(4) NOT NULL CHECK (actor_type IN ('user', 'role')),
    ref_id UUID NOT NULL,
    PRIMARY KEY (company_id, stage, actor_type, ref_id)
);
