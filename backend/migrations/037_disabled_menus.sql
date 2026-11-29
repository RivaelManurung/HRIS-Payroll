CREATE TABLE IF NOT EXISTS disabled_menus (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    menu_key VARCHAR(120) NOT NULL,
    disabled_by UUID REFERENCES users(id),
    disabled_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, menu_key)
);
