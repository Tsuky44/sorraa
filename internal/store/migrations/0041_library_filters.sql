-- Saved filters of the library (UI-03, ADR 0039): a name given to criteria
-- of the listing, so that every device and client finds them again.

CREATE TABLE library_filters (
    id       INTEGER PRIMARY KEY,
    name     TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    -- The criteria as a JSON object of the store's own format
    -- (store.criteriaRecord).
    criteria TEXT    NOT NULL
) STRICT;
