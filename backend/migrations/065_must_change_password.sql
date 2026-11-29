-- SEC-17: a temporary password must be replaced at first login. Existing accounts stay unflagged.
ALTER TABLE users ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;
