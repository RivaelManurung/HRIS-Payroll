ALTER TABLE pay_components ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id);
ALTER TABLE candidates ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id);
