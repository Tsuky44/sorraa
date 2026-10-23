-- Webhooks (API-03, ADR 0020): the addresses sorraa tells what happens to
-- the library. A delivery is an event of the history; the cursor of a
-- webhook is the last event it went through, so that none is skipped.

CREATE TABLE webhooks (
    id      INTEGER PRIMARY KEY,
    name    TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    url     TEXT    NOT NULL,
    -- Sealed (NF-05, ADR 0014).
    secret  TEXT    NOT NULL,
    -- The kinds of event delivered, separated by commas; empty means all.
    events  TEXT    NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    -- The last event of the history the webhook went through.
    cursor     INTEGER NOT NULL DEFAULT 0,
    last_error TEXT    NOT NULL DEFAULT ''
) STRICT;
