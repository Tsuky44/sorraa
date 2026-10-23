-- API keys (API-01, NF-04, ADR 0023): what a tool presents to talk to the
-- API. Only the SHA-256 of a key is kept; the key itself is shown once, when
-- it is made.

CREATE TABLE api_keys (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    -- The first characters of the key, to tell keys apart in a list.
    prefix       TEXT    NOT NULL,
    hash         TEXT    NOT NULL UNIQUE,
    created_at   INTEGER NOT NULL,
    -- 0 is "never used".
    last_used_at INTEGER NOT NULL DEFAULT 0
) STRICT;
