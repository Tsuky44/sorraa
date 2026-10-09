-- Indexers: the Newznab and Torznab services releases are looked for at
-- (EF-20), shared by every media (EA-01).

CREATE TABLE indexers (
    id       INTEGER PRIMARY KEY,
    name     TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    protocol TEXT    NOT NULL CHECK (protocol IN ('newznab', 'torznab')),
    url      TEXT    NOT NULL,
    -- Sealed (NF-05, ADR 0014); empty when the indexer needs no key.
    api_key  TEXT    NOT NULL DEFAULT '',
    enabled  INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    -- 1 is asked first.
    priority INTEGER NOT NULL DEFAULT 25,
    -- The call limits; 0 sets none.
    daily_limit          INTEGER NOT NULL DEFAULT 0,
    min_interval_seconds INTEGER NOT NULL DEFAULT 0,
    -- What the limits are checked against; 0 is "never".
    window_started_at INTEGER NOT NULL DEFAULT 0,
    window_calls      INTEGER NOT NULL DEFAULT 0,
    last_call_at      INTEGER NOT NULL DEFAULT 0,
    blocked_until     INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX indexers_priority ON indexers (priority, name, id);
