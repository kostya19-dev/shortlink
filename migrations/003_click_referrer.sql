ALTER TABLE clicks ADD COLUMN referrer text NOT NULL DEFAULT '' CHECK (octet_length(referrer) <= 253);
