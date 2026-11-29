-- SEC-07: logout revokes sessions server-side. A token whose iat is not after tokens_valid_after is rejected.
ALTER TABLE users ADD COLUMN IF NOT EXISTS tokens_valid_after TIMESTAMP WITH TIME ZONE;
