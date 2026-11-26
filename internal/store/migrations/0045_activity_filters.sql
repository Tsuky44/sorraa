-- Saved filters of the activity (EF-23, EF-41, ADR 0045): criteria of one
-- tab kept under a name, so that every device and client finds them again.

CREATE TABLE activity_filters (
    id       INTEGER PRIMARY KEY,
    -- queue, ended, blocklist or history.
    tab      TEXT    NOT NULL,
    name     TEXT    NOT NULL COLLATE NOCASE,
    -- The criteria as a JSON object of the store's own format
    -- (store.activityRecord).
    criteria TEXT    NOT NULL,
    UNIQUE (tab, name)
) STRICT;
