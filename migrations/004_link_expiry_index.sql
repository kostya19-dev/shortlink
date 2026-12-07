CREATE INDEX links_expires_at_idx ON links (expires_at) WHERE expires_at IS NOT NULL;
