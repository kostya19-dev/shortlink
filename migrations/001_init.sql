CREATE TABLE links (
    code varchar(11) PRIMARY KEY CHECK (code ~ '^[A-Za-z0-9_-]{11}$'),
    url text NOT NULL CHECK (octet_length(url) BETWEEN 1 AND 2048),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz,
    CHECK (expires_at IS NULL OR expires_at > created_at)
);

CREATE INDEX links_created_at_idx ON links (created_at DESC, code DESC);

CREATE TABLE clicks (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    link_code varchar(11) NOT NULL REFERENCES links(code) ON DELETE CASCADE,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX clicks_link_time_idx ON clicks (link_code, occurred_at);
